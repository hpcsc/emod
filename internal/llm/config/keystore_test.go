//go:build unit

package config_test

import (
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
