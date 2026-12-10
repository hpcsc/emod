//go:build unit && !windows

package config_test

import (
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"

	"github.com/hpcsc/emod/internal/llm/config"
)

func TestKeyStoreOnUnix(t *testing.T) {
	failingOSCredentialStore := func() { keyring.MockInitWithError(errors.New("the secret service is not running")) }
	writes := []struct {
		name              string
		osCredentialStore func()
		write             func(keys config.KeyStore) error
	}{
		{name: "a save when the OS credential store fails", osCredentialStore: failingOSCredentialStore, write: func(keys config.KeyStore) error {
			return keys.Save("anthropic", "api.anthropic.com", "sk-ant-typed")
		}},
		{name: "a save that removes the copy of the name", osCredentialStore: keyring.MockInit, write: func(keys config.KeyStore) error {
			return keys.Save("anthropic", "api.anthropic.com", "sk-ant-typed")
		}},
		{name: "a clear", osCredentialStore: keyring.MockInit, write: func(keys config.KeyStore) error {
			return keys.Clear("anthropic", "api.anthropic.com")
		}},
		{name: "a save with no typed key that moves the copy of the name", osCredentialStore: keyring.MockInit, write: func(keys config.KeyStore) error {
			return config.SaveAPIKey(config.Settings{}, mapEnv(map[string]string{}), keys)
		}},
	}

	t.Run("mode", func(t *testing.T) {
		for _, tc := range writes {
			t.Run("gives a credentials file with mode 0644 mode 0600 after "+tc.name+" under the umask 000", func(t *testing.T) {
				tc.osCredentialStore()
				path := credentialsFile(t, `{"anthropic/api.anthropic.com": "sk-ant-old", "openai/api.openai.com": "sk-openai"}`)
				require.NoError(t, os.Chmod(path, 0o644))
				withUmask(t, 0o000)

				err := tc.write(keyStore(t, map[string]string{}, path))

				require.NoError(t, err)
				require.Equal(t, os.FileMode(0o600), modeOf(t, path))
			})
		}

		t.Run("gives a credentials file that it creates mode 0600 under the umask 000", func(t *testing.T) {
			failingOSCredentialStore()
			path := missingFile(t)
			withUmask(t, 0o000)

			err := keyStore(t, map[string]string{}, path).Save("anthropic", "api.anthropic.com", "sk-ant-typed")

			require.NoError(t, err)
			require.Equal(t, os.FileMode(0o600), modeOf(t, path))
		})
	})

	t.Run("write", func(t *testing.T) {
		for _, tc := range writes {
			t.Run("refuses "+tc.name+" to a credentials file that its owner cannot write, without the key, and the file keeps its bytes", func(t *testing.T) {
				skipAsRoot(t)
				tc.osCredentialStore()
				original := `{"anthropic/api.anthropic.com": "sk-ant-old", "openai/api.openai.com": "sk-openai"}`
				path := credentialsFile(t, original)
				require.NoError(t, os.Chmod(path, 0o400))

				err := tc.write(keyStore(t, map[string]string{}, path))

				require.ErrorContains(t, err, "writing credentials file "+path)
				require.NotContains(t, err.Error(), "sk-ant")
				require.Equal(t, original, contentOf(t, path))
			})
		}
	})
}
