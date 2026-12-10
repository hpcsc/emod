//go:build unit

package config_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"

	"github.com/hpcsc/emod/internal/llm/config"
)

func TestKeyStore(t *testing.T) {
	t.Run("key", func(t *testing.T) {
		t.Run("answers the key of the OS credential store before the key of the credentials file", func(t *testing.T) {
			keyring.MockInit()
			require.NoError(t, keyring.Set("emod", "anthropic/api.anthropic.com", "sk-ant-from-the-os"))
			path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-from-the-file"}`)
			keys := keyStore(t, map[string]string{}, path)

			key, source, err := keys.Key("anthropic", "api.anthropic.com")

			require.NoError(t, err)
			require.Equal(t, []string{"sk-ant-from-the-os", "the OS credential store"}, []string{key, source})
		})

		t.Run("answers the key of the credentials file, with its path as the source, when the OS credential store holds none", func(t *testing.T) {
			keyring.MockInit()
			path := credentialsFile(t, `{"openai/openrouter.ai": "sk-or-from-the-file"}`)
			keys := keyStore(t, map[string]string{}, path)

			key, source, err := keys.Key("openai", "openrouter.ai")

			require.NoError(t, err)
			require.Equal(t, []string{"sk-or-from-the-file", path}, []string{key, source})
		})

		t.Run("answers the key of the credentials file when the OS credential store holds an empty key under the name", func(t *testing.T) {
			keyring.MockInit()
			require.NoError(t, keyring.Set("emod", "anthropic/api.anthropic.com", ""))
			path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-from-the-file"}`)
			keys := keyStore(t, map[string]string{}, path)

			key, source, err := keys.Key("anthropic", "api.anthropic.com")

			require.NoError(t, err)
			require.Equal(t, []string{"sk-ant-from-the-file", path}, []string{key, source})
		})

		t.Run("answers the key of the credentials file and no error when the OS credential store fails", func(t *testing.T) {
			keyring.MockInitWithError(errors.New("the secret service is not running"))
			path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-from-the-file"}`)
			keys := keyStore(t, map[string]string{}, path)

			key, source, err := keys.Key("anthropic", "api.anthropic.com")

			require.NoError(t, err)
			require.Equal(t, []string{"sk-ant-from-the-file", path}, []string{key, source})
		})

		t.Run("answers no key and no error for a name that neither holds, also with no credentials file", func(t *testing.T) {
			cases := []struct {
				name string
				path func(t *testing.T) string
			}{
				{name: "a credentials file that holds other names", path: func(t *testing.T) string {
					return credentialsFile(t, `{"openai/api.openai.com": "sk-openai"}`)
				}},
				{name: "no credentials file", path: missingFile},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					keyring.MockInit()
					keys := keyStore(t, map[string]string{}, tc.path(t))

					key, source, err := keys.Key("anthropic", "api.anthropic.com")

					require.NoError(t, err)
					require.Equal(t, []string{"", ""}, []string{key, source})
				})
			}
		})

		t.Run("does not answer a key under the name of another host or another provider", func(t *testing.T) {
			keyring.MockInit()
			require.NoError(t, keyring.Set("emod", "anthropic/gateway.example.com", "sk-ant-for-the-gateway"))
			require.NoError(t, keyring.Set("emod", "openai/api.anthropic.com", "sk-for-openai"))
			path := credentialsFile(t, `{"anthropic/gateway.example.com:8443": "sk-ant-for-another-port", "openai/api.anthropic.com": "sk-for-openai"}`)
			keys := keyStore(t, map[string]string{}, path)

			key, source, err := keys.Key("anthropic", "api.anthropic.com")

			require.NoError(t, err)
			require.Equal(t, []string{"", ""}, []string{key, source})
		})

		t.Run("with EMOD_AI_KEY_STORE=file, answers the key of the credentials file and never the key of the OS credential store", func(t *testing.T) {
			keyring.MockInit()
			require.NoError(t, keyring.Set("emod", "anthropic/api.anthropic.com", "sk-ant-from-the-os"))
			require.NoError(t, keyring.Set("emod", "openai/api.openai.com", "sk-openai-from-the-os"))
			path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-from-the-file"}`)
			keys := keyStore(t, map[string]string{"EMOD_AI_KEY_STORE": "file"}, path)

			anthropicKey, anthropicSource, anthropicErr := keys.Key("anthropic", "api.anthropic.com")
			openaiKey, openaiSource, openaiErr := keys.Key("openai", "api.openai.com")

			require.NoError(t, errors.Join(anthropicErr, openaiErr))
			require.Equal(t, []string{"sk-ant-from-the-file", path, "", ""}, []string{anthropicKey, anthropicSource, openaiKey, openaiSource})
		})

		t.Run("refuses a credentials file that does not parse with its path, and repeats no text of the file", func(t *testing.T) {
			cases := []struct {
				name     string
				contents string
			}{
				{name: "a line of a config file", contents: "anthropic/api.anthropic.com=sk-ant-4417\n"},
				{name: "a key that is not text", contents: `{"anthropic/api.anthropic.com": 4417}`},
				{name: "an object that is not closed", contents: `{"anthropic/api.anthropic.com": "sk-ant-4417"`},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					keyring.MockInit()
					path := credentialsFile(t, tc.contents)
					keys := keyStore(t, map[string]string{}, path)

					key, _, err := keys.Key("anthropic", "api.anthropic.com")

					require.ErrorContains(t, err, "credentials file "+path+" could not be parsed")
					require.NotContains(t, err.Error(), "4417")
					require.Empty(t, key)
				})
			}
		})

		t.Run("refuses a credentials file that it cannot read, with its path", func(t *testing.T) {
			keyring.MockInit()
			path := t.TempDir()
			keys := keyStore(t, map[string]string{}, path)

			_, _, err := keys.Key("anthropic", "api.anthropic.com")

			require.ErrorContains(t, err, "reading credentials file "+path)
		})
	})

	t.Run("save", func(t *testing.T) {
		t.Run("puts the key in the OS credential store, answers it as the source, and Key then answers it", func(t *testing.T) {
			keyring.MockInit()
			path := missingFile(t)
			keys := keyStore(t, map[string]string{}, path)

			source, err := keys.Save("anthropic", "api.anthropic.com", "sk-ant-typed")

			require.NoError(t, err)
			key, keySource, err := keys.Key("anthropic", "api.anthropic.com")
			require.NoError(t, err)
			require.Equal(t, []string{"the OS credential store", "sk-ant-typed", "the OS credential store"}, []string{source, key, keySource})
			require.NoFileExists(t, path)
		})

		t.Run("removes the copy of the name from the credentials file, and keeps each other name", func(t *testing.T) {
			keyring.MockInit()
			path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-old", "anthropic/gateway.example.com": "sk-ant-gateway", "openai/api.anthropic.com": "sk-for-openai"}`)
			keys := keyStore(t, map[string]string{}, path)

			source, err := keys.Save("anthropic", "api.anthropic.com", "sk-ant-typed")

			require.NoError(t, err)
			require.Equal(t, "the OS credential store", source)
			require.Equal(t, map[string]string{"anthropic/gateway.example.com": "sk-ant-gateway", "openai/api.anthropic.com": "sk-for-openai"}, credentialsIn(t, path))
		})

		t.Run("keeps the bytes of a credentials file that holds no copy of the name", func(t *testing.T) {
			keyring.MockInit()
			original := "{ \"openai/api.openai.com\":\"sk-openai\" }"
			path := credentialsFile(t, original)
			keys := keyStore(t, map[string]string{}, path)

			_, err := keys.Save("anthropic", "api.anthropic.com", "sk-ant-typed")

			require.NoError(t, err)
			require.Equal(t, original, contentOf(t, path))
		})

		t.Run("writes the key to the credentials file when the OS credential store fails, keeps each other name, and answers the path", func(t *testing.T) {
			keyring.MockInitWithError(errors.New("the secret service is not running"))
			path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-old", "openai/api.openai.com": "sk-openai"}`)
			keys := keyStore(t, map[string]string{}, path)

			source, err := keys.Save("anthropic", "api.anthropic.com", "sk-ant-typed")

			require.NoError(t, err)
			require.Equal(t, path, source)
			require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-typed", "openai/api.openai.com": "sk-openai"}, credentialsIn(t, path))
		})

		t.Run("creates the credentials file and its folder when the OS credential store fails, and Key then answers the key with the path", func(t *testing.T) {
			keyring.MockInitWithError(errors.New("the secret service is not running"))
			path := filepath.Join(t.TempDir(), "emod", "credentials.json")
			keys := keyStore(t, map[string]string{}, path)

			_, err := keys.Save("openai", "openrouter.ai", "sk-or-typed")

			require.NoError(t, err)
			key, source, err := keys.Key("openai", "openrouter.ai")
			require.NoError(t, err)
			require.Equal(t, []string{"sk-or-typed", path}, []string{key, source})
		})

		t.Run("writes the credentials file that a link names, and the link stays a link", func(t *testing.T) {
			keyring.MockInitWithError(errors.New("the secret service is not running"))
			chdirToScratch(t)
			dir := t.TempDir()
			named := filepath.Join(dir, "dotfiles", "credentials.json")
			require.NoError(t, os.MkdirAll(filepath.Dir(named), 0o700))
			require.NoError(t, os.WriteFile(named, []byte(`{"openai/api.openai.com": "sk-openai"}`), 0o600))
			path := filepath.Join(dir, "home", "credentials.json")
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.Symlink("../dotfiles/credentials.json", path))
			keys := keyStore(t, map[string]string{}, path)

			_, err := keys.Save("anthropic", "api.anthropic.com", "sk-ant-typed")

			require.NoError(t, err)
			require.Equal(t, "../dotfiles/credentials.json", linkOf(t, path))
			require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-typed", "openai/api.openai.com": "sk-openai"}, credentialsIn(t, named))
		})

		t.Run("with EMOD_AI_KEY_STORE=file, writes only the credentials file, and the OS credential store keeps what it holds", func(t *testing.T) {
			keyring.MockInit()
			require.NoError(t, keyring.Set("emod", "anthropic/api.anthropic.com", "sk-ant-in-the-os"))
			path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-old"}`)
			keys := keyStore(t, map[string]string{"EMOD_AI_KEY_STORE": "file"}, path)

			anthropicSource, anthropicErr := keys.Save("anthropic", "api.anthropic.com", "sk-ant-typed")
			openaiSource, openaiErr := keys.Save("openai", "api.openai.com", "sk-openai-typed")

			require.NoError(t, errors.Join(anthropicErr, openaiErr))
			require.Equal(t, []string{path, path}, []string{anthropicSource, openaiSource})
			require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-typed", "openai/api.openai.com": "sk-openai-typed"}, credentialsIn(t, path))
			require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-in-the-os", "openai/api.openai.com": ""}, osKeys(t, "anthropic/api.anthropic.com", "openai/api.openai.com"))
		})

		t.Run("refuses a credentials file that does not parse, puts nothing in the OS credential store, and the file keeps its bytes", func(t *testing.T) {
			keyring.MockInit()
			original := "anthropic/api.anthropic.com=sk-ant-old\n"
			path := credentialsFile(t, original)
			keys := keyStore(t, map[string]string{}, path)

			_, err := keys.Save("anthropic", "api.anthropic.com", "sk-ant-typed")

			require.ErrorContains(t, err, "credentials file "+path+" could not be parsed")
			require.NotContains(t, err.Error(), "sk-ant-typed")
			require.Equal(t, original, contentOf(t, path))
			require.Equal(t, map[string]string{"anthropic/api.anthropic.com": ""}, osKeys(t, "anthropic/api.anthropic.com"))
		})

		t.Run("refuses an endpoint with no host, without the key in the refusal, and changes neither store", func(t *testing.T) {
			keyring.MockInit()
			path := missingFile(t)
			keys := keyStore(t, map[string]string{}, path)

			_, err := keys.Save("openai", "", "sk-openai-typed")

			require.ErrorContains(t, err, "no host")
			require.NotContains(t, err.Error(), "sk-openai-typed")
			require.NoFileExists(t, path)
			require.Equal(t, map[string]string{"openai/": ""}, osKeys(t, "openai/"))
		})

		t.Run("refuses an empty key, and both stores keep the key of the name", func(t *testing.T) {
			keyring.MockInit()
			require.NoError(t, keyring.Set("emod", "anthropic/api.anthropic.com", "sk-ant-in-the-os"))
			original := `{"anthropic/api.anthropic.com": "sk-ant-in-the-file"}`
			path := credentialsFile(t, original)
			keys := keyStore(t, map[string]string{}, path)

			_, err := keys.Save("anthropic", "api.anthropic.com", "")

			require.ErrorContains(t, err, "empty API key")
			require.Equal(t, original, contentOf(t, path))
			require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-in-the-os"}, osKeys(t, "anthropic/api.anthropic.com"))
		})
	})

	t.Run("clear", func(t *testing.T) {
		t.Run("removes the key of the name from the OS credential store and from the credentials file, and keeps each other name", func(t *testing.T) {
			keyring.MockInit()
			for name, key := range map[string]string{
				"anthropic/api.anthropic.com":   "sk-ant-in-the-os",
				"anthropic/gateway.example.com": "sk-ant-gateway-in-the-os",
				"openai/api.anthropic.com":      "sk-for-openai-in-the-os",
			} {
				require.NoError(t, keyring.Set("emod", name, key))
			}
			path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-in-the-file", "anthropic/gateway.example.com:8443": "sk-ant-port-in-the-file", "openai/api.openai.com": "sk-openai-in-the-file"}`)
			keys := keyStore(t, map[string]string{}, path)

			err := keys.Clear("anthropic", "api.anthropic.com")

			require.NoError(t, err)
			require.Equal(t, map[string]string{"anthropic/gateway.example.com:8443": "sk-ant-port-in-the-file", "openai/api.openai.com": "sk-openai-in-the-file"}, credentialsIn(t, path))
			require.Equal(t, map[string]string{
				"anthropic/api.anthropic.com":   "",
				"anthropic/gateway.example.com": "sk-ant-gateway-in-the-os",
				"openai/api.anthropic.com":      "sk-for-openai-in-the-os",
			}, osKeys(t, "anthropic/api.anthropic.com", "anthropic/gateway.example.com", "openai/api.anthropic.com"))
			key, source, err := keys.Key("anthropic", "api.anthropic.com")
			require.NoError(t, err)
			require.Equal(t, []string{"", ""}, []string{key, source})
		})

		t.Run("is no error for a name that neither holds, and changes no file", func(t *testing.T) {
			cases := []struct {
				name     string
				original string
			}{
				{name: "a credentials file that holds other names", original: "{ \"openai/api.openai.com\":\"sk-openai\" }"},
				{name: "no credentials file"},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					keyring.MockInit()
					path := missingFile(t)
					if tc.original != "" {
						path = credentialsFile(t, tc.original)
					}
					keys := keyStore(t, map[string]string{}, path)

					err := keys.Clear("anthropic", "api.anthropic.com")

					require.NoError(t, err)
					if tc.original == "" {
						require.NoFileExists(t, path)
						return
					}
					require.Equal(t, tc.original, contentOf(t, path))
				})
			}
		})

		t.Run("removes the key of the credentials file and is no error when the OS credential store fails", func(t *testing.T) {
			keyring.MockInitWithError(errors.New("the secret service is not running"))
			path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-in-the-file", "openai/api.openai.com": "sk-openai"}`)
			keys := keyStore(t, map[string]string{}, path)

			err := keys.Clear("anthropic", "api.anthropic.com")

			require.NoError(t, err)
			require.Equal(t, map[string]string{"openai/api.openai.com": "sk-openai"}, credentialsIn(t, path))
		})

		t.Run("with EMOD_AI_KEY_STORE=file, removes the key from the credentials file only, and the OS credential store keeps it", func(t *testing.T) {
			keyring.MockInit()
			require.NoError(t, keyring.Set("emod", "anthropic/api.anthropic.com", "sk-ant-in-the-os"))
			path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-in-the-file"}`)
			keys := keyStore(t, map[string]string{"EMOD_AI_KEY_STORE": "file"}, path)

			err := keys.Clear("anthropic", "api.anthropic.com")

			require.NoError(t, err)
			require.Equal(t, map[string]string{}, credentialsIn(t, path))
			require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-in-the-os"}, osKeys(t, "anthropic/api.anthropic.com"))
		})

		t.Run("refuses a credentials file that does not parse, and both stores keep the key", func(t *testing.T) {
			keyring.MockInit()
			require.NoError(t, keyring.Set("emod", "anthropic/api.anthropic.com", "sk-ant-in-the-os"))
			original := "anthropic/api.anthropic.com=sk-ant-in-the-file\n"
			path := credentialsFile(t, original)
			keys := keyStore(t, map[string]string{}, path)

			err := keys.Clear("anthropic", "api.anthropic.com")

			require.ErrorContains(t, err, "credentials file "+path+" could not be parsed")
			require.NotContains(t, err.Error(), "sk-ant")
			require.Equal(t, original, contentOf(t, path))
			require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-in-the-os"}, osKeys(t, "anthropic/api.anthropic.com"))
		})
	})

	t.Run("new", func(t *testing.T) {
		t.Run("refuses a value of EMOD_AI_KEY_STORE other than file, and names file", func(t *testing.T) {
			_, err := config.NewKeyStore(mapEnv(map[string]string{"EMOD_AI_KEY_STORE": "keychain"}), missingFile(t))

			require.EqualError(t, err, `EMOD_AI_KEY_STORE has an invalid value "keychain": the accepted value is file`)
		})
	})

	t.Run("credentials path", func(t *testing.T) {
		t.Run("is credentials.json beside the config file in the home directory", func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)

			path, err := config.CredentialsPath()

			require.NoError(t, err)
			require.Equal(t, filepath.Join(home, ".config", "emod", "credentials.json"), path)
		})

		t.Run("reports that the credentials file cannot be found without a home directory", func(t *testing.T) {
			t.Setenv("HOME", "")

			_, err := config.CredentialsPath()

			require.ErrorContains(t, err, "determining home directory for ~/.config/emod/credentials.json")
		})
	})
}

func keyStore(t *testing.T, env map[string]string, path string) config.KeyStore {
	t.Helper()
	keys, err := config.NewKeyStore(mapEnv(env), path)
	require.NoError(t, err)
	return keys
}

func credentialsFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "credentials.json")
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	return path
}

func credentialsIn(t *testing.T, path string) map[string]string {
	t.Helper()
	var fileKeys map[string]string
	require.NoError(t, json.Unmarshal([]byte(contentOf(t, path)), &fileKeys))
	return fileKeys
}

func osKeys(t *testing.T, names ...string) map[string]string {
	t.Helper()
	keys := map[string]string{}
	for _, name := range names {
		key, err := keyring.Get("emod", name)
		if !errors.Is(err, keyring.ErrNotFound) {
			require.NoError(t, err)
		}
		keys[name] = key
	}
	return keys
}
