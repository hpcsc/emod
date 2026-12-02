//go:build unit

package desktop_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/hpcsc/emod/internal/desktop"
	"github.com/stretchr/testify/require"
)

type settingAnswer struct {
	Value    string            `json:"value"`
	Variable string            `json:"variable"`
	Default  string            `json:"default"`
	Defaults map[string]string `json:"defaults"`
}

type settingsAnswer struct {
	Provider   settingAnswer `json:"provider"`
	Endpoint   settingAnswer `json:"endpoint"`
	Model      settingAnswer `json:"model"`
	CheapModel settingAnswer `json:"cheap_model"`
	Effort     settingAnswer `json:"effort"`
	Error      string        `json:"error"`
}

func TestAIService(t *testing.T) {
	t.Run("settings", func(t *testing.T) {
		t.Run("answers each setting of the config file in the home directory with its value, its variable and its defaults", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_ENDPOINT=http://localhost:11434/v1\nEMOD_AI_MODEL_CHEAP=file-cheap\n")
			service := desktop.NewAIService(environment(map[string]string{
				"EMOD_AI_MODEL":  "env-model",
				"EMOD_AI_EFFORT": "high",
			}))

			answer := settingsOf(t, service)

			require.Equal(t, settingsAnswer{
				Provider:   settingAnswer{Value: "openai", Default: "anthropic", Defaults: map[string]string{"anthropic": "anthropic", "openai": "anthropic"}},
				Endpoint:   settingAnswer{Value: "http://localhost:11434/v1", Defaults: map[string]string{"anthropic": "", "openai": ""}},
				Model:      settingAnswer{Value: "env-model", Variable: "EMOD_AI_MODEL", Defaults: map[string]string{"anthropic": "claude-opus-4-8", "openai": ""}},
				CheapModel: settingAnswer{Value: "file-cheap", Default: "env-model", Defaults: map[string]string{"anthropic": "claude-haiku-4-5", "openai": "env-model"}},
				Effort:     settingAnswer{Value: "high", Variable: "EMOD_AI_EFFORT", Default: "medium", Defaults: map[string]string{"anthropic": "medium", "openai": "medium"}},
			}, answer)
		})

		t.Run("answers a change to the config file at the next call", func(t *testing.T) {
			path := configFileInHome(t, "EMOD_AI_MODEL=first-model\n")
			service := desktop.NewAIService(environment(map[string]string{}))
			require.Equal(t, "first-model", settingsOf(t, service).Model.Value)

			require.NoError(t, os.WriteFile(path, []byte("EMOD_AI_MODEL=second-model\n"), 0o600))

			require.Equal(t, "second-model", settingsOf(t, service).Model.Value)
		})

		t.Run("holds no part of an API key that the environment sets", func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			service := desktop.NewAIService(environment(map[string]string{
				"EMOD_AI_PROVIDER":  "anthropic",
				"EMOD_AI_API_KEY":   "sk-emod-4417",
				"ANTHROPIC_API_KEY": "sk-ant-9023",
				"OPENAI_API_KEY":    "sk-openai-6658",
			}))

			answer := service.Settings()

			require.Contains(t, answer, `"anthropic"`)
			for _, part := range []string{"sk-", "4417", "9023", "6658"} {
				require.NotContains(t, answer, part)
			}
		})
	})

	t.Run("errors", func(t *testing.T) {
		t.Run("answers the error envelope for a config file that holds the API key", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_API_KEY=sk-in-the-file-3381\n")
			service := desktop.NewAIService(environment(map[string]string{}))

			answer := settingsOf(t, service)

			require.Contains(t, answer.Error, "holds EMOD_AI_API_KEY")
			require.NotContains(t, answer.Error, "3381")
			require.Equal(t, settingsAnswer{Error: answer.Error}, answer)
		})

		t.Run("answers the error envelope with no part of an API key on a line it cannot parse", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_API_KEY sk-ant-api03-5129\n")
			service := desktop.NewAIService(environment(map[string]string{}))

			answer := settingsOf(t, service)

			require.Contains(t, answer.Error, "line 2")
			for _, part := range []string{"sk-", "5129"} {
				require.NotContains(t, answer.Error, part)
			}
		})

		t.Run("answers the error envelope for a config file that cannot be read", func(t *testing.T) {
			path := configFileInHome(t, "")
			require.NoError(t, os.Remove(path))
			require.NoError(t, os.Mkdir(path, 0o700))
			service := desktop.NewAIService(environment(map[string]string{}))

			answer := settingsOf(t, service)

			require.Contains(t, answer.Error, path)
		})

		t.Run("answers the error envelope without a home directory", func(t *testing.T) {
			t.Setenv("HOME", "")
			service := desktop.NewAIService(environment(map[string]string{"EMOD_AI_MODEL": "env-model"}))

			answer := settingsOf(t, service)

			require.Contains(t, answer.Error, "home directory")
			require.Equal(t, settingsAnswer{Error: answer.Error}, answer)
		})
	})
}

func configFileInHome(t *testing.T, contents string) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".config", "emod", "config")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))

	return path
}

func environment(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func settingsOf(t *testing.T, service *desktop.AIService) settingsAnswer {
	t.Helper()

	var answer settingsAnswer
	require.NoError(t, json.Unmarshal([]byte(service.Settings()), &answer))

	return answer
}
