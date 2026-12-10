//go:build unit && !windows

package desktop_test

import (
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestAIServiceOnUnix(t *testing.T) {
	t.Run("save", func(t *testing.T) {
		t.Run("answers the error of a credentials file that it cannot write without the key, and keeps the saved settings and shows them in the menu", func(t *testing.T) {
			if os.Geteuid() == 0 {
				t.Skip("root writes a file whatever its mode")
			}
			path := configFileInHome(t, "# no AI setting\n")
			keyring.MockInitWithError(errors.New("the secret service is not running"))
			t.Cleanup(keyring.MockInit)
			credentials := credentialsFileInHome(t, path, `{"openai/api.openai.com": "sk-openai-in-the-file"}`)
			require.NoError(t, os.Chmod(credentials, 0o400))
			menu := &shownMenu{}
			service := serviceShowing(t, environment(map[string]string{}), menu)

			answer := service.SaveSettings(requestOf(t, map[string]string{"provider": "anthropic", "api_key": "sk-ant-typed-4417"}))

			require.Contains(t, settingsAnswerOf(t, answer).Error, "writing credentials file "+credentials)
			require.NotContains(t, answer, "4417")
			require.Equal(t, "# no AI setting\nEMOD_AI_PROVIDER=anthropic\n", contentOf(t, path))
			require.Equal(t, shownMenu{shown: true, configured: true}, *menu)
		})
	})
}
