//go:build unit

package desktop_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/hpcsc/emod/internal/desktop"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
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

type statusAnswer struct {
	Configured   bool   `json:"configured"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Host         string `json:"host"`
	TestedTier   bool   `json:"tested_tier"`
	APIKeySource string `json:"api_key_source"`
	Error        string `json:"error"`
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

	t.Run("save", func(t *testing.T) {
		t.Run("writes the settings so that Resolve with the same environment gives them, and keeps the other lines", func(t *testing.T) {
			path := configFileInHome(t, "# my AI settings\nEMOD_AI_PROVIDER=anthropic\nOTHER_TOOL=keep me\n")
			getenv := environment(map[string]string{"OPENAI_API_KEY": "openai-key"})
			service := desktop.NewAIService(getenv)

			answer := saveOf(t, service, map[string]string{
				"provider":    "openai",
				"endpoint":    "http://localhost:11434/v1",
				"model":       "llama3.1",
				"cheap_model": "llama3.2",
				"effort":      "high",
			})

			require.Empty(t, answer.Error)
			cfg, err := config.Resolve(config.Flags{}, getenv, path)
			require.NoError(t, err)
			require.Equal(t, config.Config{
				Provider:     "openai",
				Model:        "llama3.1",
				CheapModel:   "llama3.2",
				Effort:       llm.EffortHigh,
				Endpoint:     "http://localhost:11434/v1",
				APIKey:       "openai-key",
				APIKeySource: "OPENAI_API_KEY",
			}, cfg)
			require.Equal(t, "# my AI settings\nEMOD_AI_PROVIDER=openai\nOTHER_TOOL=keep me\nEMOD_AI_ENDPOINT=http://localhost:11434/v1\nEMOD_AI_MODEL=llama3.1\nEMOD_AI_MODEL_CHEAP=llama3.2\nEMOD_AI_EFFORT=high\n", contentOf(t, path))
		})

		t.Run("answers the saved settings, and the next Settings call of the same service answers them", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_MODEL=old-model\nEMOD_AI_EFFORT=low\n")
			service := desktop.NewAIService(environment(map[string]string{}))
			require.Equal(t, "old-model", settingsOf(t, service).Model.Value)

			answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": "new-model", "effort": "xhigh"})

			want := map[string]string{"provider": "anthropic", "endpoint": "", "model": "new-model", "cheap_model": "", "effort": "xhigh"}
			require.Equal(t, want, valuesOf(answer))
			require.Equal(t, want, valuesOf(settingsOf(t, service)))
		})

		t.Run("saves anthropic settings with no API key in the environment", func(t *testing.T) {
			path := configFileInHome(t, "")
			service := desktop.NewAIService(environment(map[string]string{}))

			answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": "claude-model"})

			require.Empty(t, answer.Error)
			require.Equal(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_MODEL=claude-model\n", contentOf(t, path))
		})

		t.Run("creates the config file and its folder in the home directory", func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			service := desktop.NewAIService(environment(map[string]string{}))

			answer := saveOf(t, service, map[string]string{"provider": "openai", "model": "gpt-test"})

			require.Empty(t, answer.Error)
			require.Equal(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=gpt-test\n", contentOf(t, filepath.Join(home, ".config", "emod", "config")))
		})

		t.Run("variables", func(t *testing.T) {
			t.Run("keeps the line of a setting that a variable gives, whatever the request holds", func(t *testing.T) {
				path := configFileInHome(t, "EMOD_AI_MODEL=file-model\nEMOD_AI_EFFORT=low\n")
				service := desktop.NewAIService(environment(map[string]string{"EMOD_AI_MODEL": "env-model"}))

				answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": "request-model", "effort": "high"})

				require.Empty(t, answer.Error)
				require.Equal(t, "EMOD_AI_MODEL=file-model\nEMOD_AI_EFFORT=high\nEMOD_AI_PROVIDER=anthropic\n", contentOf(t, path))
			})

			t.Run("checks the value of the variable and not the value of the request", func(t *testing.T) {
				original := "EMOD_AI_MODEL=file-model\n"
				path := configFileInHome(t, original)
				service := desktop.NewAIService(environment(map[string]string{"EMOD_AI_PROVIDER": "openai"}))

				answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": ""})

				require.Contains(t, answer.Error, "EMOD_AI_MODEL is required for the openai provider")
				require.Equal(t, original, contentOf(t, path))
			})
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name    string
				values  map[string]string
				refusal string
			}{
				{name: "an unknown provider", values: map[string]string{"provider": "bedrock", "model": "new-model"}, refusal: `EMOD_AI_PROVIDER has an invalid value "bedrock"`},
				{name: "an unknown effort", values: map[string]string{"provider": "anthropic", "effort": "ultra"}, refusal: `EMOD_AI_EFFORT has an invalid value "ultra"`},
				{name: "the openai provider with no model", values: map[string]string{"provider": "openai", "endpoint": "http://localhost:11434/v1"}, refusal: "EMOD_AI_MODEL is required for the openai provider"},
				{name: "no setting and no EMOD_AI_API_KEY", values: map[string]string{}, refusal: "AI is not configured"},
				{name: "a value that the config file cannot hold", values: map[string]string{"provider": "anthropic", "model": " new-model"}, refusal: "the config file cannot hold a value with spaces around it"},
			}

			for _, tc := range cases {
				t.Run("refuses "+tc.name+" with the error of the configuration, and the file keeps its bytes", func(t *testing.T) {
					original := "# my AI settings\nEMOD_AI_PROVIDER=anthropic\nEMOD_AI_MODEL=old-model\n"
					path := configFileInHome(t, original)
					service := desktop.NewAIService(environment(map[string]string{}))

					answer := saveOf(t, service, tc.values)

					require.Contains(t, answer.Error, tc.refusal)
					require.Equal(t, settingsAnswer{Error: answer.Error}, answer)
					require.Equal(t, original, contentOf(t, path))
				})
			}

			requests := []struct {
				name    string
				request string
			}{
				{name: "a request that is not valid JSON", request: `{"provider": {"value": "openai"`},
				{name: "a request with a key that the service does not read", request: `{"provider": {"value": "anthropic"}, "cheapModel": {"value": "new-model"}}`},
			}

			for _, tc := range requests {
				t.Run("answers the error envelope for "+tc.name+", and the file keeps its bytes", func(t *testing.T) {
					original := "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_MODEL_CHEAP=old-model\n"
					path := configFileInHome(t, original)
					service := desktop.NewAIService(environment(map[string]string{}))

					var answer settingsAnswer
					require.NoError(t, json.Unmarshal([]byte(service.SaveSettings(tc.request)), &answer))

					require.Contains(t, answer.Error, "reading the settings to save")
					require.Equal(t, original, contentOf(t, path))
				})
			}

			t.Run("answers the error envelope for a config file that the configuration refuses, and the file keeps its bytes", func(t *testing.T) {
				original := "EMOD_AI_API_KEY=sk-in-the-file-3381\n"
				path := configFileInHome(t, original)
				service := desktop.NewAIService(environment(map[string]string{}))

				answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": "new-model"})

				require.Contains(t, answer.Error, "holds EMOD_AI_API_KEY")
				require.NotContains(t, answer.Error, "3381")
				require.Equal(t, original, contentOf(t, path))
			})

			t.Run("answers the error envelope without a home directory", func(t *testing.T) {
				t.Chdir(t.TempDir())
				t.Setenv("HOME", "")
				service := desktop.NewAIService(environment(map[string]string{}))

				answer := saveOf(t, service, map[string]string{"provider": "openai", "model": "gpt-test"})

				require.Contains(t, answer.Error, "home directory")
			})
		})
	})

	t.Run("status", func(t *testing.T) {
		t.Run("answers that AI is not configured with no AI setting in the environment or the config file", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			service := desktop.NewAIService(environment(map[string]string{}))

			require.Equal(t, statusAnswer{}, statusOf(t, service))
		})

		t.Run("answers the provider, the model, the host of the endpoint, the tested tier and EMOD_AI_API_KEY as the source of the key", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_ENDPOINT=https://gateway.example.com:8443/anthropic/v1\n")
			service := desktop.NewAIService(environment(map[string]string{
				"EMOD_AI_MODEL":     "claude-opus-5-5",
				"EMOD_AI_API_KEY":   "emod-api-key",
				"ANTHROPIC_API_KEY": "anthropic-api-key",
			}))

			require.Equal(t, statusAnswer{
				Configured:   true,
				Provider:     "anthropic",
				Model:        "claude-opus-5-5",
				Host:         "gateway.example.com:8443",
				TestedTier:   true,
				APIKeySource: "EMOD_AI_API_KEY",
			}, statusOf(t, service))
		})

		t.Run("names the key variable of the provider when only that variable gives the key", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=gpt-test\n")
			service := desktop.NewAIService(environment(map[string]string{"OPENAI_API_KEY": "openai-api-key"}))

			require.Equal(t, statusAnswer{
				Configured:   true,
				Provider:     "openai",
				Model:        "gpt-test",
				Host:         "the OpenAI API",
				APIKeySource: "OPENAI_API_KEY",
			}, statusOf(t, service))
		})

		t.Run("answers a configuration with no API key as configured, with no source of the key", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
			service := desktop.NewAIService(environment(map[string]string{}))

			require.Equal(t, statusAnswer{
				Configured: true,
				Provider:   "anthropic",
				Model:      "claude-opus-4-8",
				Host:       "the Anthropic API",
				TestedTier: true,
			}, statusOf(t, service))
		})

		t.Run("answers the host of an endpoint URL, and no host for an endpoint that is not a URL", func(t *testing.T) {
			hosts := map[string]string{}
			for _, endpoint := range []string{"http://user:secret@localhost:11434/v1?token=8812", "localhost:11434/v1?token=8812", "http://[::1"} {
				configFileInHome(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=llama3.1\nEMOD_AI_ENDPOINT="+endpoint+"\n")
				service := desktop.NewAIService(environment(map[string]string{}))

				hosts[endpoint] = statusOf(t, service).Host
			}

			require.Equal(t, map[string]string{
				"http://user:secret@localhost:11434/v1?token=8812": "localhost:11434",
				"localhost:11434/v1?token=8812":                    "",
				"http://[::1":                                      "",
			}, hosts)
		})

		t.Run("answers a change to the config file at the next call", func(t *testing.T) {
			path := configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
			service := desktop.NewAIService(environment(map[string]string{}))
			require.Equal(t, "anthropic", statusOf(t, service).Provider)

			require.NoError(t, os.WriteFile(path, []byte("EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=llama3.1\n"), 0o600))

			require.Equal(t, "openai", statusOf(t, service).Provider)
		})

		t.Run("holds no part of an API key that the environment sets", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
			service := desktop.NewAIService(environment(map[string]string{
				"EMOD_AI_API_KEY":   "sk-emod-4417",
				"ANTHROPIC_API_KEY": "sk-ant-9023",
				"OPENAI_API_KEY":    "sk-openai-6658",
			}))

			answer := service.Status()

			require.Contains(t, answer, `"EMOD_AI_API_KEY"`)
			for _, part := range []string{"sk-", "4417", "9023", "6658"} {
				require.NotContains(t, answer, part)
			}
		})

		t.Run("refusals", func(t *testing.T) {
			t.Run("answers the message of a configuration that refuses the settings", func(t *testing.T) {
				configFileInHome(t, "EMOD_AI_PROVIDER=bedrock\n")
				service := desktop.NewAIService(environment(map[string]string{}))

				answer := statusOf(t, service)

				require.Contains(t, answer.Error, `EMOD_AI_PROVIDER has an invalid value "bedrock"`)
				require.Equal(t, statusAnswer{Error: answer.Error}, answer)
			})

			t.Run("answers the error envelope with no part of the key for a config file that holds the API key", func(t *testing.T) {
				configFileInHome(t, "EMOD_AI_API_KEY=sk-in-the-file-3381\n")
				service := desktop.NewAIService(environment(map[string]string{}))

				answer := statusOf(t, service)

				require.Contains(t, answer.Error, "holds EMOD_AI_API_KEY")
				require.NotContains(t, answer.Error, "3381")
				require.Equal(t, statusAnswer{Error: answer.Error}, answer)
			})

			t.Run("answers the error envelope without a home directory", func(t *testing.T) {
				t.Setenv("HOME", "")
				service := desktop.NewAIService(environment(map[string]string{"EMOD_AI_PROVIDER": "anthropic"}))

				answer := statusOf(t, service)

				require.Contains(t, answer.Error, "home directory")
				require.Equal(t, statusAnswer{Error: answer.Error}, answer)
			})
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

func statusOf(t *testing.T, service *desktop.AIService) statusAnswer {
	t.Helper()

	var answer statusAnswer
	require.NoError(t, json.Unmarshal([]byte(service.Status()), &answer))

	return answer
}

func saveOf(t *testing.T, service *desktop.AIService, values map[string]string) settingsAnswer {
	t.Helper()

	request := map[string]map[string]string{}
	for key, value := range values {
		request[key] = map[string]string{"value": value}
	}
	b, err := json.Marshal(request)
	require.NoError(t, err)

	var answer settingsAnswer
	require.NoError(t, json.Unmarshal([]byte(service.SaveSettings(string(b))), &answer))

	return answer
}

func valuesOf(answer settingsAnswer) map[string]string {
	return map[string]string{
		"provider":    answer.Provider.Value,
		"endpoint":    answer.Endpoint.Value,
		"model":       answer.Model.Value,
		"cheap_model": answer.CheapModel.Value,
		"effort":      answer.Effort.Value,
	}
}

func contentOf(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(content)
}
