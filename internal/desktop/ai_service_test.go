//go:build unit

package desktop_test

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hpcsc/emod/examples"
	"github.com/hpcsc/emod/internal/ai/dcb"
	"github.com/hpcsc/emod/internal/ai/grounding"
	"github.com/hpcsc/emod/internal/arrange"
	"github.com/hpcsc/emod/internal/desktop"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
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

type checkAnswer struct {
	Text         string `json:"text"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
	Error        string `json:"error"`
}

type connection struct {
	model   llm.Model
	err     error
	configs []config.Config
}

func (c *connection) connect(_ context.Context, cfg config.Config) (llm.Model, error) {
	c.configs = append(c.configs, cfg)
	if c.err != nil {
		return nil, c.err
	}
	return c.model, nil
}

type shownMenu struct {
	shown         bool
	configured    bool
	undoAvailable []bool
}

func (m *shownMenu) Show(configured bool) {
	m.shown = true
	m.configured = configured
}

func (m *shownMenu) SetUndoAvailable(available bool) {
	m.undoAvailable = append(m.undoAvailable, available)
}

type waitingMenu struct {
	release chan struct{}
}

func (m *waitingMenu) Show(bool) {
	if m.release != nil {
		<-m.release
	}
}

func (m *waitingMenu) SetUndoAvailable(bool) {}

type heardProgress struct {
	reports []string
}

func (p *heardProgress) AttemptEnded(report string) {
	p.reports = append(p.reports, report)
}

type keySourceAnswer struct {
	Source   string `json:"source"`
	Variable string `json:"variable"`
	Host     string `json:"host"`
	Error    string `json:"error"`
}

type statusAnswer struct {
	Configured    bool              `json:"configured"`
	Provider      string            `json:"provider"`
	Model         string            `json:"model"`
	Host          string            `json:"host"`
	TestedTier    bool              `json:"tested_tier"`
	Notice        string            `json:"notice"`
	APIKeySources map[string]string `json:"api_key_sources"`
	Error         string            `json:"error"`
}

type recordAnswer struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type usageAnswer struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type changeAnswer struct {
	Action  string `json:"action"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	InFocus bool   `json:"in_focus"`
}

type editAnswer struct {
	Source    string         `json:"source"`
	Diff      string         `json:"diff"`
	Changes   []changeAnswer `json:"changes"`
	Added     []recordAnswer `json:"added"`
	Removed   []recordAnswer `json:"removed"`
	Converged bool           `json:"converged"`
	Attempts  int            `json:"attempts"`
	Notes     string         `json:"notes"`
	Usage     *usageAnswer   `json:"usage"`
	Error     string         `json:"error"`
}

type partAnswer struct {
	Text    string `json:"text"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	InModel bool   `json:"in_model"`
}

type askAnswer struct {
	Parts []partAnswer `json:"parts"`
	Usage *usageAnswer `json:"usage"`
	Error string       `json:"error"`
}

type elementAnswer struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

type findingAnswer struct {
	File       string        `json:"file"`
	Line       int           `json:"line"`
	Column     int           `json:"column"`
	Severity   string        `json:"severity"`
	Message    string        `json:"message"`
	RuleName   string        `json:"rule_name"`
	Confidence float64       `json:"confidence"`
	Direction  string        `json:"direction"`
	Evidence   string        `json:"evidence"`
	Element    elementAnswer `json:"element"`
	NodeLine   int           `json:"node_line"`
	NodeColumn int           `json:"node_column"`
}

type reviewAnswer struct {
	Findings       []findingAnswer `json:"findings"`
	Threshold      float64         `json:"threshold"`
	BelowThreshold int             `json:"below_threshold"`
	Usage          *usageAnswer    `json:"usage"`
	Error          string          `json:"error"`
}

type moveAnswer struct {
	Findings []findingAnswer `json:"findings"`
	Error    string          `json:"error"`
}

type offeredChoice struct {
	Letter string `json:"letter"`
	Text   string `json:"text"`
}

type askedQuestion struct {
	Number  int             `json:"number"`
	Topic   string          `json:"topic"`
	Text    string          `json:"text"`
	Choices []offeredChoice `json:"choices"`
}

type questionnaireAnswer struct {
	Questions []askedQuestion `json:"questions"`
	Usage     *usageAnswer    `json:"usage"`
	Error     string          `json:"error"`
}

type answerGiven struct {
	Number int    `json:"number"`
	Letter string `json:"letter,omitempty"`
	Text   string `json:"text,omitempty"`
}

type ruleAnswer struct {
	Slice string `json:"slice"`
	Text  string `json:"text"`
}

type draftAnswer struct {
	Source      string         `json:"source"`
	SVG         string         `json:"svg"`
	Converged   bool           `json:"converged"`
	Attempts    int            `json:"attempts"`
	Assumptions []string       `json:"assumptions"`
	Rules       []ruleAnswer   `json:"rules"`
	Diagnostics []recordAnswer `json:"diagnostics"`
	Usage       *usageAnswer   `json:"usage"`
	Error       string         `json:"error"`
}

func TestAIService(t *testing.T) {
	t.Run("settings", func(t *testing.T) {
		t.Run("answers each setting of the config file in the home directory with its value, its variable and its defaults", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_ENDPOINT=http://localhost:11434/v1\nEMOD_AI_MODEL_CHEAP=file-cheap\n")
			service := serviceWithNoModel(t, environment(map[string]string{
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
			service := serviceWithNoModel(t, environment(map[string]string{}))
			require.Equal(t, "first-model", settingsOf(t, service).Model.Value)

			require.NoError(t, os.WriteFile(path, []byte("EMOD_AI_MODEL=second-model\n"), 0o600))

			require.Equal(t, "second-model", settingsOf(t, service).Model.Value)
		})

		t.Run("holds no part of an API key that the environment sets", func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			service := serviceWithNoModel(t, environment(map[string]string{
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
			service := serviceWithNoModel(t, getenv)

			answer := saveOf(t, service, map[string]string{
				"provider":    "openai",
				"endpoint":    "http://localhost:11434/v1",
				"model":       "llama3.1",
				"cheap_model": "llama3.2",
				"effort":      "high",
			})

			require.Empty(t, answer.Error)
			keys, err := config.NewKeyStore(getenv, filepath.Join(t.TempDir(), "credentials.json"))
			require.NoError(t, err)
			cfg, err := config.Resolve(config.Flags{}, getenv, path, keys)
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
			service := serviceWithNoModel(t, environment(map[string]string{}))
			require.Equal(t, "old-model", settingsOf(t, service).Model.Value)

			answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": "new-model", "effort": "xhigh"})

			want := map[string]string{"provider": "anthropic", "endpoint": "", "model": "new-model", "cheap_model": "", "effort": "xhigh"}
			require.Equal(t, want, valuesOf(answer))
			require.Equal(t, want, valuesOf(settingsOf(t, service)))
		})

		t.Run("saves anthropic settings with no API key in the environment", func(t *testing.T) {
			path := configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))

			answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": "claude-model"})

			require.Empty(t, answer.Error)
			require.Equal(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_MODEL=claude-model\n", contentOf(t, path))
		})

		t.Run("creates the config file and its folder in the home directory", func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			service := serviceWithNoModel(t, environment(map[string]string{}))

			answer := saveOf(t, service, map[string]string{"provider": "openai", "model": "gpt-test"})

			require.Empty(t, answer.Error)
			require.Equal(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=gpt-test\n", contentOf(t, filepath.Join(home, ".config", "emod", "config")))
		})

		t.Run("variables", func(t *testing.T) {
			t.Run("keeps the line of a setting that a variable gives, whatever the request holds", func(t *testing.T) {
				path := configFileInHome(t, "EMOD_AI_MODEL=file-model\nEMOD_AI_EFFORT=low\n")
				service := serviceWithNoModel(t, environment(map[string]string{"EMOD_AI_MODEL": "env-model"}))

				answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": "request-model", "effort": "high"})

				require.Empty(t, answer.Error)
				require.Equal(t, "EMOD_AI_MODEL=file-model\nEMOD_AI_EFFORT=high\nEMOD_AI_PROVIDER=anthropic\n", contentOf(t, path))
			})

			t.Run("checks the value of the variable and not the value of the request", func(t *testing.T) {
				original := "EMOD_AI_MODEL=file-model\n"
				path := configFileInHome(t, original)
				service := serviceWithNoModel(t, environment(map[string]string{"EMOD_AI_PROVIDER": "openai"}))

				answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": ""})

				require.Contains(t, answer.Error, "EMOD_AI_MODEL is required for the openai provider")
				require.Equal(t, original, contentOf(t, path))
			})
		})

		t.Run("api key", func(t *testing.T) {
			t.Run("saves a typed key in the OS credential store under the provider and the host of the saved endpoint, and the config file and the answer hold no key", func(t *testing.T) {
				path := configFileInHome(t, "")
				osCredentialStore(t, map[string]string{})
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := service.SaveSettings(requestOf(t, map[string]string{"provider": "openai", "endpoint": "https://Gateway.example.com/v1", "model": "llama3.1", "api_key": "sk-openai-typed-4417"}))

				require.NotContains(t, answer, "4417")
				require.Equal(t, "openai", settingsAnswerOf(t, answer).Provider.Value)
				require.Equal(t, map[string]string{"openai/gateway.example.com": "sk-openai-typed-4417", "openai/api.openai.com": ""}, osKeysOf(t, "openai/gateway.example.com", "openai/api.openai.com"))
				require.Equal(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_ENDPOINT=https://Gateway.example.com/v1\nEMOD_AI_MODEL=llama3.1\n", contentOf(t, path))
			})

			t.Run("accepts a typed key with every setting empty, and AI is then configured with the key under anthropic/api.anthropic.com", func(t *testing.T) {
				configFileInHome(t, "")
				osCredentialStore(t, map[string]string{})
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := saveOf(t, service, map[string]string{"api_key": "sk-ant-typed-4417"})

				require.Empty(t, answer.Error)
				require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-typed-4417"}, osKeysOf(t, "anthropic/api.anthropic.com"))
				status := statusOf(t, service)
				require.Equal(t, []any{true, "anthropic", "the OS credential store"}, []any{status.Configured, status.Provider, status.APIKeySources["anthropic"]})
			})

			t.Run("saves a typed key without the spaces and the line breaks around it", func(t *testing.T) {
				configFileInHome(t, "")
				osCredentialStore(t, map[string]string{})
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := saveOf(t, service, map[string]string{"provider": "anthropic", "api_key": " \t sk-ant-typed-4417 \r\n"})

				require.Empty(t, answer.Error)
				require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-typed-4417"}, osKeysOf(t, "anthropic/api.anthropic.com"))
			})

			t.Run("keeps the key that the OS credential store holds when no key is typed", func(t *testing.T) {
				configFileInHome(t, "")
				osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"})
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": "claude-model", "api_key": ""})

				require.Empty(t, answer.Error)
				require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"}, osKeysOf(t, "anthropic/api.anthropic.com"))
			})

			t.Run("moves the key of the credentials file into the OS credential store when no key is typed, and keeps each other name of the file", func(t *testing.T) {
				configPath := configFileInHome(t, "")
				osCredentialStore(t, map[string]string{})
				path := credentialsFileInHome(t, configPath, `{"anthropic/api.anthropic.com": "sk-ant-in-the-file", "openai/api.openai.com": "sk-openai-in-the-file"}`)
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := saveOf(t, service, map[string]string{"provider": "anthropic"})

				require.Empty(t, answer.Error)
				require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-in-the-file"}, osKeysOf(t, "anthropic/api.anthropic.com"))
				require.Equal(t, map[string]string{"openai/api.openai.com": "sk-openai-in-the-file"}, credentialsIn(t, path))
			})

			t.Run("writes a typed key to the credentials file when the OS credential store fails, and Status then names the file", func(t *testing.T) {
				configPath := configFileInHome(t, "")
				keyring.MockInitWithError(errors.New("the secret service is not running"))
				t.Cleanup(keyring.MockInit)
				path := filepath.Join(filepath.Dir(configPath), "credentials.json")
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := saveOf(t, service, map[string]string{"provider": "anthropic", "api_key": "sk-ant-typed-4417"})

				require.Empty(t, answer.Error)
				require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-typed-4417"}, credentialsIn(t, path))
				require.Equal(t, map[string]string{"anthropic": path, "openai": ""}, statusOf(t, service).APIKeySources)
			})

			t.Run("saves no typed key when a variable gives the key", func(t *testing.T) {
				for _, variable := range []string{"EMOD_AI_API_KEY", "ANTHROPIC_API_KEY"} {
					t.Run(variable, func(t *testing.T) {
						path := configFileInHome(t, "")
						osCredentialStore(t, map[string]string{})
						service := serviceWithNoModel(t, environment(map[string]string{variable: "sk-ant-from-the-variable"}))

						answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": "claude-model", "api_key": "sk-ant-typed-4417"})

						require.Empty(t, answer.Error)
						require.Equal(t, map[string]string{"anthropic/api.anthropic.com": ""}, osKeysOf(t, "anthropic/api.anthropic.com"))
						require.Equal(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_MODEL=claude-model\n", contentOf(t, path))
					})
				}
			})

			t.Run("saves the settings of an endpoint with no host when no key is typed", func(t *testing.T) {
				path := configFileInHome(t, "")
				osCredentialStore(t, map[string]string{})
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := saveOf(t, service, map[string]string{"provider": "openai", "endpoint": "localhost:11434/v1", "model": "llama3.1"})

				require.Empty(t, answer.Error)
				require.Equal(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_ENDPOINT=localhost:11434/v1\nEMOD_AI_MODEL=llama3.1\n", contentOf(t, path))
			})

			t.Run("refuses a typed key with settings that cannot be saved, saves no key, writes no file, and holds no key in the refusal", func(t *testing.T) {
				cases := []struct {
					name        string
					values      map[string]string
					credentials string
					refusal     string
				}{
					{name: "an endpoint with no host", values: map[string]string{"provider": "openai", "endpoint": "localhost:11434/v1", "model": "llama3.1"}, refusal: "an API key needs an endpoint with a host"},
					{name: "an unknown provider", values: map[string]string{"provider": "bedrock", "model": "new-model"}, refusal: `EMOD_AI_PROVIDER has an invalid value "bedrock"`},
					{name: "a value that the config file cannot hold", values: map[string]string{"provider": "anthropic", "model": " new-model"}, refusal: "the config file cannot hold a value with spaces around it"},
					{name: "a credentials file that does not parse", values: map[string]string{"provider": "anthropic"}, credentials: `{"openai/api.openai.com": "sk-openai-in-the-file"`, refusal: "could not be parsed"},
				}

				for _, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						original := "# my AI settings\nEMOD_AI_PROVIDER=anthropic\nEMOD_AI_MODEL=old-model\n"
						path := configFileInHome(t, original)
						osCredentialStore(t, map[string]string{})
						if tc.credentials != "" {
							credentialsFileInHome(t, path, tc.credentials)
						}
						service := serviceWithNoModel(t, environment(map[string]string{}))
						tc.values["api_key"] = "sk-typed-4417"

						answer := service.SaveSettings(requestOf(t, tc.values))

						require.Contains(t, settingsAnswerOf(t, answer).Error, tc.refusal)
						require.NotContains(t, answer, "4417")
						require.Equal(t, original, contentOf(t, path))
						require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "", "openai/": "", "bedrock/api.anthropic.com": ""}, osKeysOf(t, "anthropic/api.anthropic.com", "openai/", "bedrock/api.anthropic.com"))
					})
				}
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
					service := serviceWithNoModel(t, environment(map[string]string{}))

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
				{name: "a request with the API key under a key that the service does not read", request: `{"provider": {"value": "anthropic"}, "apiKey": {"value": "sk-ant-typed-4417"}}`},
			}

			for _, tc := range requests {
				t.Run("answers the error envelope for "+tc.name+", and the file keeps its bytes", func(t *testing.T) {
					original := "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_MODEL_CHEAP=old-model\n"
					path := configFileInHome(t, original)
					service := serviceWithNoModel(t, environment(map[string]string{}))

					var answer settingsAnswer
					require.NoError(t, json.Unmarshal([]byte(service.SaveSettings(tc.request)), &answer))

					require.Contains(t, answer.Error, "reading the settings to save")
					require.NotContains(t, answer.Error, "4417")
					require.Equal(t, original, contentOf(t, path))
				})
			}

			t.Run("answers the error envelope for a config file that the configuration refuses, and the file keeps its bytes", func(t *testing.T) {
				original := "EMOD_AI_API_KEY=sk-in-the-file-3381\n"
				path := configFileInHome(t, original)
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := saveOf(t, service, map[string]string{"provider": "anthropic", "model": "new-model"})

				require.Contains(t, answer.Error, "holds EMOD_AI_API_KEY")
				require.NotContains(t, answer.Error, "3381")
				require.Equal(t, original, contentOf(t, path))
			})

			t.Run("answers the error envelope without a home directory", func(t *testing.T) {
				t.Chdir(t.TempDir())
				t.Setenv("HOME", "")
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := saveOf(t, service, map[string]string{"provider": "openai", "model": "gpt-test"})

				require.Contains(t, answer.Error, "home directory")
			})

			t.Run("refuses a value of EMOD_AI_KEY_STORE other than file, and the file keeps its bytes", func(t *testing.T) {
				original := "EMOD_AI_PROVIDER=anthropic\n"
				path := configFileInHome(t, original)
				service := serviceWithNoModel(t, environment(map[string]string{"EMOD_AI_KEY_STORE": "keychain"}))

				answer := saveOf(t, service, map[string]string{"provider": "openai", "model": "gpt-test"})

				require.Equal(t, settingsAnswer{Error: `EMOD_AI_KEY_STORE has an invalid value "keychain": the accepted value is file`}, answer)
				require.Equal(t, original, contentOf(t, path))
			})
		})
	})

	t.Run("check", func(t *testing.T) {
		t.Run("sends one request to the model and answers its text, its input tokens and its output tokens", func(t *testing.T) {
			configFileInHome(t, "")
			model := llm.NewFake(llm.Response{Text: "Hello.", Usage: llm.Usage{InputTokens: 12, OutputTokens: 3}})
			service := desktop.NewAIService(environment(map[string]string{"ANTHROPIC_API_KEY": "anthropic-key"}), (&connection{model: model}).connect, nil, nil)

			answer := checkOf(t, service, map[string]string{"provider": "anthropic"})

			require.Equal(t, checkAnswer{Text: "Hello.", InputTokens: 12, OutputTokens: 3}, answer)
			require.Len(t, model.Requests(), 1)
			messages := model.Requests()[0].Messages
			require.Len(t, messages, 1)
			require.Equal(t, "user", messages[0].Role)
			require.NotEmpty(t, strings.TrimSpace(messages[0].Content))
		})

		t.Run("connects with the values of the request, also when the config file holds other values, and the file keeps its bytes", func(t *testing.T) {
			original := "# my AI settings\nEMOD_AI_PROVIDER=anthropic\nEMOD_AI_MODEL=file-model\n"
			path := configFileInHome(t, original)
			connection := &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}
			service := desktop.NewAIService(environment(map[string]string{"OPENAI_API_KEY": "openai-key", "ANTHROPIC_API_KEY": "anthropic-key"}), connection.connect, nil, nil)

			answer := checkOf(t, service, map[string]string{
				"provider":    "openai",
				"endpoint":    "http://localhost:11434/v1",
				"model":       "llama3.1",
				"cheap_model": "llama3.2",
				"effort":      "low",
			})

			require.Empty(t, answer.Error)
			require.Equal(t, []config.Config{{
				Provider:     "openai",
				Model:        "llama3.1",
				CheapModel:   "llama3.2",
				Effort:       llm.EffortLow,
				Endpoint:     "http://localhost:11434/v1",
				APIKey:       "openai-key",
				APIKeySource: "OPENAI_API_KEY",
			}}, connection.configs)
			require.Equal(t, original, contentOf(t, path))
		})

		t.Run("takes the value of a setting that a variable gives, whatever the request holds", func(t *testing.T) {
			configFileInHome(t, "")
			connection := &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}
			service := desktop.NewAIService(environment(map[string]string{"EMOD_AI_MODEL": "env-model", "EMOD_AI_API_KEY": "emod-key"}), connection.connect, nil, nil)

			checkOf(t, service, map[string]string{"provider": "anthropic", "model": "request-model", "effort": "high"})

			require.Equal(t, []config.Config{{
				Provider:     "anthropic",
				Model:        "env-model",
				CheapModel:   "claude-haiku-4-5",
				Effort:       llm.EffortHigh,
				APIKey:       "emod-key",
				APIKeySource: "EMOD_AI_API_KEY",
			}}, connection.configs)
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name    string
				request string
				refusal string
			}{
				{name: "an unknown provider", request: `{"provider": {"value": "bedrock"}, "model": {"value": "new-model"}}`, refusal: `EMOD_AI_PROVIDER has an invalid value "bedrock"`},
				{name: "anthropic settings with no API key", request: `{"provider": {"value": "anthropic"}}`, refusal: "an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment"},
				{name: "no setting and no EMOD_AI_API_KEY", request: `{}`, refusal: "AI is not configured"},
				{name: "a request that is not valid JSON", request: `{"provider": {"value": "openai"`, refusal: "reading the settings to check"},
				{name: "a request with a key that the service does not read", request: `{"provider": {"value": "openai"}, "model": {"value": "llama3.1"}, "cheapModel": {"value": "llama3.2"}}`, refusal: "reading the settings to check"},
			}

			for _, tc := range cases {
				t.Run("answers the message for "+tc.name+" and sends no request", func(t *testing.T) {
					configFileInHome(t, "")
					model := llm.NewFake(llm.Response{Text: "Hello."})
					connection := &connection{model: model}
					service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

					var answer checkAnswer
					require.NoError(t, json.Unmarshal([]byte(service.CheckSettings(context.Background(), tc.request)), &answer))

					require.Contains(t, answer.Error, tc.refusal)
					require.Equal(t, checkAnswer{Error: answer.Error}, answer)
					require.Empty(t, connection.configs)
					require.Empty(t, model.Requests())
				})
			}
		})

		t.Run("key store", func(t *testing.T) {
			t.Run("answers the error envelope for a value of EMOD_AI_KEY_STORE other than file, and connects to no model", func(t *testing.T) {
				configFileInHome(t, "")
				connection := &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}
				service := desktop.NewAIService(environment(map[string]string{"EMOD_AI_KEY_STORE": "keychain", "OPENAI_API_KEY": "openai-key"}), connection.connect, nil, nil)

				answer := checkOf(t, service, map[string]string{"provider": "openai", "model": "llama3.1"})

				require.Equal(t, checkAnswer{Error: `EMOD_AI_KEY_STORE has an invalid value "keychain": the accepted value is file`}, answer)
				require.Empty(t, connection.configs)
			})

			t.Run("connects with the key that the key store keeps for the provider and the host of the endpoint of the request", func(t *testing.T) {
				cases := []struct {
					name   string
					values map[string]string
					key    string
					source string
				}{
					{name: "the endpoint of the config file", values: map[string]string{"provider": "openai", "model": "llama3.1", "endpoint": "https://gateway.example.com/v1"}, key: "sk-openai-gateway", source: "the OS credential store"},
					{name: "another host than the config file names", values: map[string]string{"provider": "openai", "model": "llama3.1", "endpoint": "http://localhost:11434/v1"}},
					{name: "the anthropic provider with no endpoint", values: map[string]string{"provider": "anthropic"}, key: "sk-ant-default", source: "the OS credential store"},
				}

				for _, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						configFileInHome(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=llama3.1\nEMOD_AI_ENDPOINT=https://gateway.example.com/v1\n")
						osCredentialStore(t, map[string]string{"openai/gateway.example.com": "sk-openai-gateway", "openai/api.openai.com": "sk-openai-default", "anthropic/api.anthropic.com": "sk-ant-default"})
						connection := &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}
						service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

						answer := checkOf(t, service, tc.values)

						require.Equal(t, checkAnswer{Text: "Hello."}, answer)
						require.Len(t, connection.configs, 1)
						require.Equal(t, []string{tc.key, tc.source}, []string{connection.configs[0].APIKey, connection.configs[0].APIKeySource})
					})
				}
			})

			t.Run("hides the key of the key store and the typed key in the answer and in the error of the model", func(t *testing.T) {
				sources := []struct {
					name   string
					stored map[string]string
					values map[string]string
				}{
					{name: "the key store", stored: map[string]string{"anthropic/api.anthropic.com": "sk-ant-key-4417"}, values: map[string]string{"provider": "anthropic"}},
					{name: "the typed key", stored: map[string]string{}, values: map[string]string{"provider": "anthropic", "api_key": "sk-ant-key-4417"}},
				}
				cases := []struct {
					name  string
					model func() llm.Model
					shown string
				}{
					{name: "an answer whose text repeats the key", model: func() llm.Model { return llm.NewFake(llm.Response{Text: "Your key is sk-ant-key-4417."}) }, shown: "Your key is [API key]."},
					{name: "an error of the model that repeats the key", model: func() llm.Model {
						return llm.NewBroken().WithError(errors.New("the gateway refused the key sk-ant-key-4417"))
					}, shown: "the gateway refused the key [API key]"},
				}

				for _, source := range sources {
					for _, tc := range cases {
						t.Run(tc.name+", with the key of "+source.name, func(t *testing.T) {
							configFileInHome(t, "")
							osCredentialStore(t, source.stored)
							service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: tc.model()}).connect, nil, nil)

							answer := service.CheckSettings(context.Background(), requestOf(t, source.values))

							require.Contains(t, answer, tc.shown)
							require.NotContains(t, answer, "4417")
						})
					}
				}
			})

			t.Run("connects with no key for an endpoint with no host, also when the key store holds a key under the name of the provider with no host", func(t *testing.T) {
				configFileInHome(t, "")
				osCredentialStore(t, map[string]string{"openai/": "sk-openai-no-host"})
				connection := &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}
				service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

				answer := checkOf(t, service, map[string]string{"provider": "openai", "model": "llama3.1", "endpoint": "localhost:11434/v1"})

				require.Empty(t, answer.Error)
				require.Equal(t, []config.Config{{Provider: "openai", Model: "llama3.1", CheapModel: "llama3.1", Effort: llm.EffortMedium, Endpoint: "localhost:11434/v1"}}, connection.configs)
			})

			t.Run("refuses anthropic settings with no key, and names only the places of the key store that it reads", func(t *testing.T) {
				cases := []struct {
					name    string
					env     map[string]string
					values  map[string]string
					refusal func(home string) string
				}{
					{
						name:   "EMOD_AI_KEY_STORE=file",
						env:    map[string]string{"EMOD_AI_KEY_STORE": "file"},
						values: map[string]string{"provider": "anthropic"},
						refusal: func(home string) string {
							return "an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment, or keep the key under the name anthropic/api.anthropic.com in " + filepath.Join(home, ".config", "emod", "credentials.json") + ", or set EMOD_AI_CREDENTIAL_COMMAND to a command that prints an API key"
						},
					},
					{
						name:   "an endpoint with no host",
						env:    map[string]string{},
						values: map[string]string{"provider": "anthropic", "endpoint": "localhost:4000"},
						refusal: func(string) string {
							return "an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment"
						},
					},
				}

				for _, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						path := configFileInHome(t, "")
						home := filepath.Dir(filepath.Dir(filepath.Dir(path)))
						connection := &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}
						service := desktop.NewAIService(environment(tc.env), connection.connect, nil, nil)

						answer := checkOf(t, service, tc.values)

						require.Equal(t, checkAnswer{Error: tc.refusal(home)}, answer)
						require.Empty(t, connection.configs)
					})
				}
			})

			t.Run("answers the error envelope without a home directory, and connects to no model", func(t *testing.T) {
				t.Setenv("HOME", "")
				connection := &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}
				service := desktop.NewAIService(environment(map[string]string{"OPENAI_API_KEY": "openai-key"}), connection.connect, nil, nil)

				answer := checkOf(t, service, map[string]string{"provider": "openai", "model": "llama3.1"})

				require.Contains(t, answer.Error, "home directory")
				require.Equal(t, checkAnswer{Error: answer.Error}, answer)
				require.Empty(t, connection.configs)
			})
		})

		t.Run("api key", func(t *testing.T) {
			t.Run("connects with the typed key, without the spaces around it, before the key of the key store, and saves no key", func(t *testing.T) {
				cases := []struct {
					name   string
					values map[string]string
				}{
					{name: "the anthropic provider", values: map[string]string{"provider": "anthropic", "api_key": " sk-ant-typed-4417\n"}},
					{name: "no setting", values: map[string]string{"api_key": " sk-ant-typed-4417\n"}},
				}

				for _, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						path := configFileInHome(t, "")
						osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"})
						connection := &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}
						service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

						answer := checkOf(t, service, tc.values)

						require.Equal(t, checkAnswer{Text: "Hello."}, answer)
						require.Len(t, connection.configs, 1)
						require.Equal(t, []string{"anthropic", "sk-ant-typed-4417"}, []string{connection.configs[0].Provider, connection.configs[0].APIKey})
						require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"}, osKeysOf(t, "anthropic/api.anthropic.com"))
						require.Empty(t, contentOf(t, path))
					})
				}
			})

			t.Run("connects with the key of a variable before the typed key", func(t *testing.T) {
				configFileInHome(t, "")
				connection := &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}
				service := desktop.NewAIService(environment(map[string]string{"OPENAI_API_KEY": "sk-openai-from-the-variable"}), connection.connect, nil, nil)

				checkOf(t, service, map[string]string{"provider": "openai", "model": "llama3.1", "api_key": "sk-openai-typed-4417"})

				require.Len(t, connection.configs, 1)
				require.Equal(t, []string{"sk-openai-from-the-variable", "OPENAI_API_KEY"}, []string{connection.configs[0].APIKey, connection.configs[0].APIKeySource})
			})

			t.Run("answers a refusal of the configuration without the typed key, and connects to no model", func(t *testing.T) {
				configFileInHome(t, "")
				connection := &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}
				service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

				answer := service.CheckSettings(context.Background(), requestOf(t, map[string]string{"provider": "bedrock", "model": "new-model", "api_key": "sk-typed-4417"}))

				require.Contains(t, checkAnswerOf(t, answer).Error, `EMOD_AI_PROVIDER has an invalid value "bedrock"`)
				require.NotContains(t, answer, "4417")
				require.Empty(t, connection.configs)
			})
		})

		t.Run("errors", func(t *testing.T) {
			t.Run("answers the error of a connection that fails", func(t *testing.T) {
				configFileInHome(t, "")
				connection := &connection{err: errors.New("no model for the OpenAI-compatible API")}
				service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

				answer := checkOf(t, service, map[string]string{"provider": "openai", "model": "llama3.1"})

				require.Equal(t, checkAnswer{Error: "no model for the OpenAI-compatible API"}, answer)
			})

			t.Run("answers the error of the model as it is when no key is set", func(t *testing.T) {
				configFileInHome(t, "")
				failure := `http://localhost:11434/v1/chat/completions answered 404 Not Found: model "qwen9" not found`
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewBroken().WithError(errors.New(failure))}).connect, nil, nil)

				answer := checkOf(t, service, map[string]string{"provider": "openai", "model": "qwen9", "endpoint": "http://localhost:11434/v1"})

				require.Equal(t, checkAnswer{Error: failure}, answer)
			})

			t.Run("answers an error and sends no request when the context of the call is cancelled before the request", func(t *testing.T) {
				configFileInHome(t, "")
				model := llm.NewFake(llm.Response{Text: "Hello."})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)
				ctx, cancel := context.WithCancel(context.Background())
				cancel()

				answer := checkAnswerOf(t, service.CheckSettings(ctx, requestOf(t, map[string]string{"provider": "openai", "model": "llama3.1"})))

				require.NotEmpty(t, answer.Error)
				require.Equal(t, checkAnswer{Error: answer.Error}, answer)
				require.Empty(t, model.Requests())
			})
		})

		t.Run("deadline", func(t *testing.T) {
			t.Run("answers that the provider did not answer when the model does not answer in two minutes", func(t *testing.T) {
				configFileInHome(t, "")
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					start := time.Now()

					answer := checkOf(t, service, map[string]string{"provider": "openai", "model": "llama3.1"})

					require.Equal(t, checkAnswer{Error: "the provider did not answer in 2m0s"}, answer)
					require.Equal(t, 2*time.Minute, time.Since(start))
				})
			})

			t.Run("stops the request when the call is cancelled before the deadline", func(t *testing.T) {
				configFileInHome(t, "")
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					request := requestOf(t, map[string]string{"provider": "openai", "model": "llama3.1"})
					ctx, cancel := context.WithCancel(context.Background())
					answered := make(chan string, 1)
					go func() { answered <- service.CheckSettings(ctx, request) }()
					synctest.Wait()

					cancel()
					answer := checkAnswerOf(t, <-answered)

					require.Equal(t, checkAnswer{Error: "context canceled"}, answer)
				})
			})
		})

		t.Run("hides an API key that the environment sets", func(t *testing.T) {
			cases := []struct {
				name       string
				connection *connection
				shown      string
			}{
				{name: "an answer", connection: &connection{model: llm.NewFake(llm.Response{Text: "Hello."})}, shown: "Hello."},
				{name: "an answer whose text repeats the key", connection: &connection{model: llm.NewFake(llm.Response{Text: "Your key is sk-ant-4417."})}, shown: "Your key is"},
				{name: "an error of the model that repeats the key", connection: &connection{model: llm.NewBroken().WithError(errors.New("the gateway refused the key sk-ant-4417"))}, shown: "the gateway refused the key"},
				{name: "an error of the connection that repeats the key", connection: &connection{err: errors.New("no connection with the key sk-ant-4417")}, shown: "no connection with the key"},
			}

			for _, tc := range cases {
				t.Run("in "+tc.name, func(t *testing.T) {
					configFileInHome(t, "")
					service := desktop.NewAIService(environment(map[string]string{"ANTHROPIC_API_KEY": "sk-ant-4417"}), tc.connection.connect, nil, nil)

					answer := service.CheckSettings(context.Background(), requestOf(t, map[string]string{"provider": "anthropic"}))

					require.Contains(t, answer, tc.shown)
					for _, part := range []string{"sk-", "4417"} {
						require.NotContains(t, answer, part)
					}
				})
			}

			t.Run("leaves a key shorter than eight characters, which a local server takes as a placeholder, in the text", func(t *testing.T) {
				shown := map[string]string{}
				for _, key := range []string{"ollama", "sk-1234", "sk-12345"} {
					failure := errors.New(`Post "http://` + key + `:11434/v1/chat/completions": dial tcp: lookup ` + key + `: no such host`)
					service := desktop.NewAIService(environment(map[string]string{"OPENAI_API_KEY": key}), (&connection{err: failure}).connect, nil, nil)

					shown[key] = checkOf(t, service, map[string]string{"provider": "openai", "model": "llama3.1"}).Error
				}

				require.Equal(t, map[string]string{
					"ollama":   `Post "http://ollama:11434/v1/chat/completions": dial tcp: lookup ollama: no such host`,
					"sk-1234":  `Post "http://sk-1234:11434/v1/chat/completions": dial tcp: lookup sk-1234: no such host`,
					"sk-12345": `Post "http://[API key]:11434/v1/chat/completions": dial tcp: lookup [API key]: no such host`,
				}, shown)
			})
		})
	})

	t.Run("edit", func(t *testing.T) {
		const localOpenAI = "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=llama3.1\nEMOD_AI_ENDPOINT=http://localhost:11434/v1\n"

		t.Run("answers the proposal of a source that passes the check, with its diff, its notes and its tokens", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{
				Text:  "I assumed an ISO code.\n```hcl\n" + currencySource + "```\n",
				Usage: llm.Usage{InputTokens: 1200, OutputTokens: 300},
			})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := editOf(t, service, editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod"))

			require.Equal(t, editAnswer{
				Source:    currencySource,
				Diff:      answer.Diff,
				Changes:   []changeAnswer{{Action: "changed", Kind: "event", Name: "PaymentTaken", InFocus: true}},
				Added:     []recordAnswer{},
				Removed:   []recordAnswer{},
				Converged: true,
				Attempts:  1,
				Notes:     "I assumed an ISO code.",
				Usage:     &usageAnswer{InputTokens: 1200, OutputTokens: 300},
			}, answer)
			require.Contains(t, answer.Diff, "\n+          currency = required(string)\n")
			require.Contains(t, model.Requests()[0].Messages[0].Content, "Add the currency of the payment.")
		})

		t.Run("answers the keys of the proposal, with an empty list and not null for no diagnostic", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: "```hcl\n" + currencySource + "```\n"})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			raw := service.Edit(context.Background(), editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod"))

			var keys map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(raw), &keys))
			require.ElementsMatch(t, []string{"source", "diff", "changes", "added", "removed", "converged", "attempts", "notes", "usage"}, mapKeys(keys))
			require.JSONEq(t, `[]`, string(keys["added"]))
			require.JSONEq(t, `[]`, string(keys["removed"]))
		})

		t.Run("answers an empty list and not null for a proposal that changes no element", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: "```hcl\n" + paymentSource + "```\n"})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			raw := service.Edit(context.Background(), editRequestOf(t, "Keep the model as it is.", paymentSource, "billing.emod"))

			var keys map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(raw), &keys))
			require.JSONEq(t, `[]`, string(keys["changes"]))
		})

		t.Run("answers the changes of the proposal with in_focus for each, for a request with a focus", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			proposed := strings.Replace(currencySource+refundsContext, "          amount = required(int)\n        }\n      }\n\n      flow = <<-FLOW\n        command -> event:    IssueRefund",
				"          amount = required(int)\n          reason = required(string)\n        }\n      }\n\n      flow = <<-FLOW\n        command -> event:    IssueRefund", 1)
			model := llm.NewFake(llm.Response{Text: "```hcl\n" + proposed + "```\n"})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := editOf(t, service, editRequestWithFocusOf(t, "Add the currency of the payment.", paymentSource+refundsContext, "billing.emod",
				map[string]string{"kind": "event", "name": "PaymentTaken"}))

			require.True(t, answer.Converged)
			require.Equal(t, []changeAnswer{
				{Action: "changed", Kind: "event", Name: "PaymentTaken", InFocus: true},
				{Action: "changed", Kind: "event", Name: "RefundIssued", InFocus: false},
			}, answer.Changes)
		})

		t.Run("answers each change with in_focus true for a request with no focus", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			proposed := strings.Replace(currencySource+refundsContext, "          amount = required(int)\n        }\n      }\n\n      flow = <<-FLOW\n        command -> event:    IssueRefund",
				"          amount = required(int)\n          reason = required(string)\n        }\n      }\n\n      flow = <<-FLOW\n        command -> event:    IssueRefund", 1)
			model := llm.NewFake(llm.Response{Text: "```hcl\n" + proposed + "```\n"})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := editOf(t, service, editRequestOf(t, "Add the currency of the payment.", paymentSource+refundsContext, "billing.emod"))

			require.True(t, answer.Converged)
			require.Equal(t, []changeAnswer{
				{Action: "changed", Kind: "event", Name: "PaymentTaken", InFocus: true},
				{Action: "changed", Kind: "event", Name: "RefundIssued", InFocus: true},
			}, answer.Changes)
		})

		t.Run("reads the configuration at the call, and proposes the change with its effort", func(t *testing.T) {
			path := configFileInHome(t, "")
			model := llm.NewFake(
				llm.Response{Text: "```hcl\n" + strings.ReplaceAll(paymentSource, "TakePayment", "PaymentProcessed") + "```\n"},
				llm.Response{Text: "```hcl\n" + currencySource + "```\n"},
			)
			connection := &connection{model: model}
			service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)
			require.NoError(t, os.WriteFile(path, []byte(localOpenAI+"EMOD_AI_EFFORT=high\n"), 0o600))

			answer := editOf(t, service, editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod"))

			require.Empty(t, answer.Error)
			require.Equal(t, 2, answer.Attempts)
			require.Equal(t, []config.Config{{
				Provider:   "openai",
				Model:      "llama3.1",
				CheapModel: "llama3.1",
				Effort:     llm.EffortHigh,
				Endpoint:   "http://localhost:11434/v1",
			}}, connection.configs)
			require.Len(t, model.Requests(), 2)
			for _, request := range model.Requests() {
				require.Equal(t, llm.EffortHigh, request.Effort)
			}
		})

		t.Run("answers each diagnostic that the change removes as a record with the file name of the request", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: "```hcl\n" + currencySource + "```\n"})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := editOf(t, service, editRequestOf(t, "Add the currency of the payment.", strings.ReplaceAll(paymentSource, "PaymentTaken", "PaymentUpdated"), "billing.emod"))

			require.Empty(t, answer.Added)
			require.Equal(t, []recordAnswer{{
				File:     "billing.emod",
				Line:     15,
				Rule:     "state-obsession",
				Severity: "warning",
				Message:  `event "PaymentUpdated" uses a generic state-change suffix; prefer a name that describes a specific business fact`,
			}}, answer.Removed)
		})

		t.Run("answers each diagnostic that the change adds as a record when no attempt of four passes the check", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			voided := func(name string) llm.Response {
				return llm.Response{Text: "```hcl\n" + strings.Replace(paymentSource, "TakePayment -> PaymentTaken\n",
					"TakePayment -> PaymentTaken\n        command -> event:    TakePayment -> "+name+"\n", 1) + "```\n", Usage: llm.Usage{InputTokens: 10, OutputTokens: 2}}
			}
			model := llm.NewFake(voided("PaymentVoidedOne"), voided("PaymentVoidedTwo"), voided("PaymentVoidedThree"), voided("PaymentVoidedFour"))
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := editOf(t, service, editRequestOf(t, "Let a payment be voided.", paymentSource, "billing.emod"))

			require.False(t, answer.Converged)
			require.Equal(t, 4, answer.Attempts)
			require.Equal(t, []recordAnswer{{File: "billing.emod", Line: 23, Severity: "error", Message: `event "PaymentVoidedFour" does not exist`}}, answer.Added)
			require.Equal(t, &usageAnswer{InputTokens: 40, OutputTokens: 8}, answer.Usage)
		})

		t.Run("progress", func(t *testing.T) {
			t.Run("gives the listener a report of each attempt with the number of the call: attempt 1 of 4 with the new warning, then attempt 2 of 4 with no diagnostic", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(
					llm.Response{Text: "```hcl\n" + strings.ReplaceAll(paymentSource, "TakePayment", "PaymentProcessed") + "```\n"},
					llm.Response{Text: "```hcl\n" + currencySource + "```\n"},
				)
				progress := &heardProgress{}
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, progress)

				answer := editOf(t, service, editRequestOfCall(t, 7, "Add the currency of the payment.", paymentSource, "billing.emod"))

				require.Equal(t, 2, answer.Attempts)
				require.JSONEq(t, `[
					{"call_number": 7, "attempt": 1, "max_attempts": 4, "added": [{
						"file": "billing.emod",
						"line": 9,
						"rule": "command-past-tense",
						"severity": "warning",
						"message": "command \"PaymentProcessed\" appears to be past tense; commands should use imperative form (e.g. PlaceOrder, not OrderPlaced)"
					}]},
					{"call_number": 7, "attempt": 2, "max_attempts": 4, "added": []}
				]`, "["+strings.Join(progress.reports, ",")+"]")
			})

			t.Run("hides an API key that the model writes into a source that a report names", func(t *testing.T) {
				configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
				model := llm.NewFake(
					llm.Response{Text: "```hcl\n" + strings.ReplaceAll(paymentSource, "PaymentTaken", "sk-ant-key-4417Updated") + "```\n"},
					llm.Response{Text: "```hcl\n" + currencySource + "```\n"},
				)
				progress := &heardProgress{}
				service := desktop.NewAIService(environment(map[string]string{"ANTHROPIC_API_KEY": "sk-ant-key-4417"}), (&connection{model: model}).connect, nil, progress)

				editOf(t, service, editRequestOfCall(t, 7, "Add the currency of the payment.", paymentSource, "billing.emod"))

				require.Len(t, progress.reports, 2)
				require.Contains(t, progress.reports[0], "[API key]Updated")
				require.NotContains(t, strings.Join(progress.reports, "\n"), "4417")
			})
		})

		t.Run("conversion", func(t *testing.T) {
			t.Run("a conversion with a context as the focus sends the DCB system prompt of that context, and answers in_focus true for the changes of that context", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				source := paymentSource + refundsContext
				proposed := strings.Replace(currencySource+refundsContext, "          amount = required(int)\n        }\n      }\n\n      flow = <<-FLOW\n        command -> event:    IssueRefund",
					"          amount = required(int)\n          reason = required(string)\n        }\n      }\n\n      flow = <<-FLOW\n        command -> event:    IssueRefund", 1)
				model := llm.NewFake(llm.Response{Text: "```hcl\n" + proposed + "```\n"})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := editOf(t, service, editConversionOf(t, source, map[string]string{"kind": "context", "name": "Payments"}, true))

				require.True(t, answer.Converged)
				require.Equal(t, []changeAnswer{
					{Action: "changed", Kind: "event", Name: "PaymentTaken", InFocus: true},
					{Action: "changed", Kind: "event", Name: "RefundIssued", InFocus: false},
				}, answer.Changes)
				sent, _ := oracle.Parse(source, "billing.emod")
				require.Contains(t, model.Requests()[0].System, dcb.SystemPrompt(sent, "Payments"))
			})

			t.Run("a request without convert_to_dcb, with a context as the focus of a model with no DCB context, sends no line of the brief", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(llm.Response{Text: "```hcl\n" + currencySource + "```\n"})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := editOf(t, service, editRequestWithFocusOf(t, "Add the currency of the payment.", paymentSource, "billing.emod",
					map[string]string{"kind": "context", "name": "Payments"}))

				require.True(t, answer.Converged)
				system := model.Requests()[0].System
				require.Contains(t, system, grounding.Text())
				require.Empty(t, briefLinesIn(t, system))
			})
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name    string
				config  string
				request func(t *testing.T) string
				refusal string
			}{
				{name: "no AI configured", config: "", request: func(t *testing.T) string {
					return editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod")
				}, refusal: "AI is not configured"},
				{name: "the anthropic provider with no API key", config: "EMOD_AI_PROVIDER=anthropic\n", request: func(t *testing.T) string {
					return editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod")
				}, refusal: "an API key is required"},
				{name: "a request with a key that the service does not read", config: localOpenAI, request: func(*testing.T) string {
					return `{"instruction": "Add the currency of the payment.", "source": "emod = 1\n", "filename": "billing.emod", "selection": "n1"}`
				}, refusal: "reading the edit request"},
				{name: "a focus with a key that the service does not read", config: localOpenAI, request: func(t *testing.T) string {
					return editRequestWithFocusOf(t, "Add the currency of the payment.", paymentSource, "billing.emod", map[string]string{"kind": "event", "name": "PaymentTaken", "id": "n1"})
				}, refusal: "reading the edit request"},
				{name: "a focus with an empty kind", config: localOpenAI, request: func(t *testing.T) string {
					return editRequestWithFocusOf(t, "Add the currency of the payment.", paymentSource, "billing.emod", map[string]string{"kind": "", "name": "PaymentTaken"})
				}, refusal: "the focus needs a kind and a name"},
				{name: "a focus with a name of spaces", config: localOpenAI, request: func(t *testing.T) string {
					return editRequestWithFocusOf(t, "Add the currency of the payment.", paymentSource, "billing.emod", map[string]string{"kind": "event", "name": " "})
				}, refusal: "the focus needs a kind and a name"},
				{name: "a focus with no name", config: localOpenAI, request: func(t *testing.T) string {
					return editRequestWithFocusOf(t, "Add the currency of the payment.", paymentSource, "billing.emod", map[string]string{"kind": "event"})
				}, refusal: "the focus needs a kind and a name"},
				{name: "a conversion with no focus", config: localOpenAI, request: func(t *testing.T) string {
					return editConversionOf(t, paymentSource, nil, true)
				}, refusal: "a conversion to DCB needs the context as the focus"},
				{name: "a conversion with an event as the focus", config: localOpenAI, request: func(t *testing.T) string {
					return editConversionOf(t, paymentSource, map[string]string{"kind": "event", "name": "PaymentTaken"}, true)
				}, refusal: "a conversion to DCB needs the context as the focus"},
				{name: "a convert_to_dcb that is not a boolean", config: localOpenAI, request: func(t *testing.T) string {
					return editConversionOf(t, paymentSource, map[string]string{"kind": "context", "name": "Payments"}, "yes")
				}, refusal: "reading the edit request"},
				{name: "a call number that is not a number", config: localOpenAI, request: func(*testing.T) string {
					return `{"call_number": "seven", "instruction": "Add the currency of the payment.", "source": "emod = 1\n", "filename": "billing.emod"}`
				}, refusal: "reading the edit request"},
				{name: "a request that is not valid JSON", config: localOpenAI, request: func(*testing.T) string {
					return `{"instruction": "Add the currency of the payment."`
				}, refusal: "reading the edit request"},
				{name: "an empty instruction", config: localOpenAI, request: func(t *testing.T) string {
					return editRequestOf(t, "", paymentSource, "billing.emod")
				}, refusal: "the instruction is empty"},
				{name: "an instruction of spaces", config: localOpenAI, request: func(t *testing.T) string {
					return editRequestOf(t, " \n\t", paymentSource, "billing.emod")
				}, refusal: "the instruction is empty"},
				{name: "an empty source", config: localOpenAI, request: func(t *testing.T) string {
					return editRequestOf(t, "Add the currency of the payment.", "", "billing.emod")
				}, refusal: "the model source is empty"},
				{name: "a source of spaces", config: localOpenAI, request: func(t *testing.T) string {
					return editRequestOf(t, "Add the currency of the payment.", "\n  \n", "billing.emod")
				}, refusal: "the model source is empty"},
			}

			for _, tc := range cases {
				t.Run("answers the error envelope for "+tc.name+" and connects to no model", func(t *testing.T) {
					configFileInHome(t, tc.config)
					model := llm.NewFake(llm.Response{Text: "```hcl\n" + currencySource + "```\n"})
					connection := &connection{model: model}
					service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

					answer := editOf(t, service, tc.request(t))

					require.Contains(t, answer.Error, tc.refusal)
					require.Equal(t, editAnswer{Error: answer.Error}, answer)
					require.Empty(t, connection.configs)
					require.Empty(t, model.Requests())
				})
			}
		})

		t.Run("errors", func(t *testing.T) {
			t.Run("answers the error envelope for a config file that cannot be read, and connects to no model", func(t *testing.T) {
				path := configFileInHome(t, "")
				require.NoError(t, os.Remove(path))
				require.NoError(t, os.Mkdir(path, 0o700))
				connection := &connection{model: llm.NewFake(llm.Response{Text: "```hcl\n" + currencySource + "```\n"})}
				service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

				answer := editOf(t, service, editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod"))

				require.Contains(t, answer.Error, path)
				require.Equal(t, editAnswer{Error: answer.Error}, answer)
				require.Empty(t, connection.configs)
			})

			t.Run("answers the error envelope for a value of EMOD_AI_KEY_STORE other than file, and connects to no model", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				connection := &connection{model: llm.NewFake(llm.Response{Text: "```hcl\n" + currencySource + "```\n"})}
				service := desktop.NewAIService(environment(map[string]string{"EMOD_AI_KEY_STORE": "keychain"}), connection.connect, nil, nil)

				answer := editOf(t, service, editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod"))

				require.Equal(t, editAnswer{Error: `EMOD_AI_KEY_STORE has an invalid value "keychain": the accepted value is file`}, answer)
				require.Empty(t, connection.configs)
			})

			t.Run("answers the error of a connection that fails", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{err: errors.New("no model for the OpenAI-compatible API")}).connect, nil, nil)

				answer := editOf(t, service, editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod"))

				require.Equal(t, editAnswer{Error: "no model for the OpenAI-compatible API"}, answer)
			})

			t.Run("answers the error and the tokens of both calls when the model call after the first attempt fails", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(llm.Response{
					Text:  "```hcl\n" + strings.ReplaceAll(paymentSource, "TakePayment", "PaymentProcessed") + "```\n",
					Usage: llm.Usage{InputTokens: 1000, OutputTokens: 200},
				}).WithError(errors.New("the provider is unavailable")).WithUsage(llm.Usage{InputTokens: 300, OutputTokens: 5})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := editOf(t, service, editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod"))

				require.Equal(t, editAnswer{Error: "the provider is unavailable", Usage: &usageAnswer{InputTokens: 1300, OutputTokens: 205}}, answer)
			})
		})

		t.Run("deadline", func(t *testing.T) {
			t.Run("answers that the provider did not answer when the model does not answer in ten minutes", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					start := time.Now()

					answer := editOf(t, service, editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod"))

					require.Equal(t, editAnswer{Error: "the provider did not answer in 10m0s", Usage: &usageAnswer{}}, answer)
					require.Equal(t, 10*time.Minute, time.Since(start))
				})
			})

			t.Run("stops the call when its context is cancelled before the deadline", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					request := editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod")
					ctx, cancel := context.WithCancel(context.Background())
					answered := make(chan string, 1)
					go func() { answered <- service.Edit(ctx, request) }()
					synctest.Wait()

					cancel()
					answer := editAnswerOf(t, <-answered)

					require.Equal(t, editAnswer{Error: "context canceled", Usage: &usageAnswer{}}, answer)
				})
			})
		})

		t.Run("hides the API key", func(t *testing.T) {
			cases := []struct {
				name  string
				model llm.Model
				shown func(editAnswer) string
			}{
				{name: "that the model writes in its answer", model: llm.NewFake(llm.Response{Text: "Your key is sk-ant-key-4417.\n```hcl\n" + currencySource + "```\n"}), shown: func(answer editAnswer) string {
					return answer.Notes
				}},
				{name: "in the error of a failed call", model: llm.NewBroken().WithError(errors.New("the gateway refused the key sk-ant-key-4417")), shown: func(answer editAnswer) string {
					return answer.Error
				}},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
					service := desktop.NewAIService(environment(map[string]string{"ANTHROPIC_API_KEY": "sk-ant-key-4417"}), (&connection{model: tc.model}).connect, nil, nil)

					raw := service.Edit(context.Background(), editRequestOf(t, "Add the currency of the payment.", paymentSource, "billing.emod"))

					require.Contains(t, tc.shown(editAnswerOf(t, raw)), "[API key]")
					require.NotContains(t, raw, "4417")
				})
			}
		})
	})

	t.Run("ask", func(t *testing.T) {
		const localOpenAI = "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=llama3.1\nEMOD_AI_ENDPOINT=http://localhost:11434/v1\n"

		t.Run("answers the parts and the tokens of the answer to the question", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{
				Text:  "[[command:TakePayment]] produces [[event:PaymentTaken]].",
				Usage: llm.Usage{InputTokens: 900, OutputTokens: 40},
			})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := askOf(t, service, askRequestOf(t, "What does TakePayment produce?", paymentSource, "billing.emod"))

			require.Equal(t, askAnswer{
				Parts: []partAnswer{
					{Text: "TakePayment", Kind: "command", Name: "TakePayment", InModel: true},
					{Text: " produces "},
					{Text: "PaymentTaken", Kind: "event", Name: "PaymentTaken", InModel: true},
					{Text: "."},
				},
				Usage: &usageAnswer{InputTokens: 900, OutputTokens: 40},
			}, answer)
			require.Contains(t, model.Requests()[0].Messages[0].Content, "What does TakePayment produce?")
		})

		t.Run("answers exactly the keys parts and usage, and the keys text, kind, name and in_model on each part", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: "Nothing reads [[event:PaymentTaken]]"})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			raw := service.Ask(context.Background(), askRequestOf(t, "What reads PaymentTaken?", paymentSource, "billing.emod"))

			var keys map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(raw), &keys))
			require.ElementsMatch(t, []string{"parts", "usage"}, mapKeys(keys))
			var parts []map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(keys["parts"], &parts))
			require.Len(t, parts, 2)
			for _, part := range parts {
				require.ElementsMatch(t, []string{"text", "kind", "name", "in_model"}, mapKeys(part))
			}
		})

		t.Run("answers a part with in_model false for a citation of a name that the model source does not declare", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: "[[event:PaymentRefunded]]"})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := askOf(t, service, askRequestOf(t, "What follows a refund?", paymentSource, "billing.emod"))

			require.Equal(t, []partAnswer{{Text: "PaymentRefunded", Kind: "event", Name: "PaymentRefunded"}}, answer.Parts)
		})

		t.Run("answers an empty list and not null for an answer with no part", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: ""})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			raw := service.Ask(context.Background(), askRequestOf(t, "What reads PaymentTaken?", paymentSource, "billing.emod"))

			var keys map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(raw), &keys))
			require.JSONEq(t, `[]`, string(keys["parts"]))
		})

		t.Run("reads the configuration at the call, and asks the question with its effort", func(t *testing.T) {
			path := configFileInHome(t, "")
			model := llm.NewFake(llm.Response{Text: "Nothing reads it."})
			connection := &connection{model: model}
			service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)
			require.NoError(t, os.WriteFile(path, []byte(localOpenAI+"EMOD_AI_EFFORT=high\n"), 0o600))

			answer := askOf(t, service, askRequestOf(t, "What reads PaymentTaken?", paymentSource, "billing.emod"))

			require.Empty(t, answer.Error)
			require.Equal(t, []config.Config{{
				Provider:   "openai",
				Model:      "llama3.1",
				CheapModel: "llama3.1",
				Effort:     llm.EffortHigh,
				Endpoint:   "http://localhost:11434/v1",
			}}, connection.configs)
			require.Len(t, model.Requests(), 1)
			require.Equal(t, llm.EffortHigh, model.Requests()[0].Effort)
		})

		t.Run("sends the model the diagnostics of the source with the file name of the request", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: "Nothing reads it."})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)
			warnedSource := strings.ReplaceAll(paymentSource, "PaymentTaken", "PaymentUpdated")

			askOf(t, service, askRequestOf(t, "What reads PaymentUpdated?", warnedSource, "march-payments.emod"))

			require.Contains(t, model.Requests()[0].Messages[0].Content, "march-payments.emod")
		})

		t.Run("gives the progress listener no report during a question", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: "[[event:PaymentTaken]] follows [[command:TakePayment]]."})
			progress := &heardProgress{}
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, progress)

			answer := askOf(t, service, askRequestOf(t, "What follows TakePayment?", paymentSource, "billing.emod"))

			require.Len(t, answer.Parts, 4)
			require.Empty(t, progress.reports)
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name    string
				config  string
				request func(t *testing.T) string
				refusal string
			}{
				{name: "no AI configured", config: "", request: func(t *testing.T) string {
					return askRequestOf(t, "What reads PaymentTaken?", paymentSource, "billing.emod")
				}, refusal: "AI is not configured"},
				{name: "the anthropic provider with no API key", config: "EMOD_AI_PROVIDER=anthropic\n", request: func(t *testing.T) string {
					return askRequestOf(t, "What reads PaymentTaken?", paymentSource, "billing.emod")
				}, refusal: "an API key is required"},
				{name: "a request with a key that the service does not read", config: localOpenAI, request: func(*testing.T) string {
					return `{"question": "What reads PaymentTaken?", "source": "emod = 1\n", "filename": "billing.emod", "focus": {"kind": "event", "name": "PaymentTaken"}}`
				}, refusal: "reading the question"},
				{name: "a request that is not valid JSON", config: localOpenAI, request: func(*testing.T) string {
					return `{"question": "What reads PaymentTaken?"`
				}, refusal: "reading the question"},
				{name: "an empty question", config: localOpenAI, request: func(t *testing.T) string {
					return askRequestOf(t, "", paymentSource, "billing.emod")
				}, refusal: "the question is empty"},
				{name: "a question of spaces", config: localOpenAI, request: func(t *testing.T) string {
					return askRequestOf(t, " \n\t", paymentSource, "billing.emod")
				}, refusal: "the question is empty"},
				{name: "an empty source", config: localOpenAI, request: func(t *testing.T) string {
					return askRequestOf(t, "What reads PaymentTaken?", "", "billing.emod")
				}, refusal: "the model source is empty"},
				{name: "a source of spaces", config: localOpenAI, request: func(t *testing.T) string {
					return askRequestOf(t, "What reads PaymentTaken?", "\n  \n", "billing.emod")
				}, refusal: "the model source is empty"},
			}

			for _, tc := range cases {
				t.Run("answers the error envelope for "+tc.name+" and connects to no model", func(t *testing.T) {
					configFileInHome(t, tc.config)
					model := llm.NewFake(llm.Response{Text: "Nothing reads it."})
					connection := &connection{model: model}
					service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

					answer := askOf(t, service, tc.request(t))

					require.Contains(t, answer.Error, tc.refusal)
					require.Equal(t, askAnswer{Error: answer.Error}, answer)
					require.Empty(t, connection.configs)
					require.Empty(t, model.Requests())
				})
			}
		})

		t.Run("errors", func(t *testing.T) {
			t.Run("answers the error envelope of a connection that fails", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{err: errors.New("no model for the OpenAI-compatible API")}).connect, nil, nil)

				answer := askOf(t, service, askRequestOf(t, "What reads PaymentTaken?", paymentSource, "billing.emod"))

				require.Equal(t, askAnswer{Error: "no model for the OpenAI-compatible API"}, answer)
			})

			t.Run("answers the error envelope of a model call that fails, with no part and no tokens", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewBroken().WithError(errors.New("the provider is unavailable")).WithUsage(llm.Usage{InputTokens: 300, OutputTokens: 5})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := askOf(t, service, askRequestOf(t, "What reads PaymentTaken?", paymentSource, "billing.emod"))

				require.Equal(t, askAnswer{Error: "the provider is unavailable"}, answer)
			})
		})

		t.Run("deadline", func(t *testing.T) {
			t.Run("answers that the provider did not answer when the model does not answer in five minutes", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					start := time.Now()

					answer := askOf(t, service, askRequestOf(t, "What reads PaymentTaken?", paymentSource, "billing.emod"))

					require.Equal(t, askAnswer{Error: "the provider did not answer in 5m0s"}, answer)
					require.Equal(t, 5*time.Minute, time.Since(start))
				})
			})

			t.Run("stops the call when its context is cancelled before the deadline", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					request := askRequestOf(t, "What reads PaymentTaken?", paymentSource, "billing.emod")
					ctx, cancel := context.WithCancel(context.Background())
					answered := make(chan string, 1)
					go func() { answered <- service.Ask(ctx, request) }()
					synctest.Wait()

					cancel()
					answer := askAnswerOf(t, <-answered)

					require.Equal(t, askAnswer{Error: "context canceled"}, answer)
				})
			})
		})

		t.Run("hides the API key", func(t *testing.T) {
			cases := []struct {
				name  string
				model llm.Model
				shown func(askAnswer) string
			}{
				{name: "that the model writes in its answer", model: llm.NewFake(llm.Response{Text: "Your key is sk-ant-key-4417."}), shown: func(answer askAnswer) string {
					var text strings.Builder
					for _, part := range answer.Parts {
						text.WriteString(part.Text)
					}
					return text.String()
				}},
				{name: "in the error of a failed call", model: llm.NewBroken().WithError(errors.New("the gateway refused the key sk-ant-key-4417")), shown: func(answer askAnswer) string {
					return answer.Error
				}},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
					service := desktop.NewAIService(environment(map[string]string{"ANTHROPIC_API_KEY": "sk-ant-key-4417"}), (&connection{model: tc.model}).connect, nil, nil)

					raw := service.Ask(context.Background(), askRequestOf(t, "What reads PaymentTaken?", paymentSource, "billing.emod"))

					require.Contains(t, tc.shown(askAnswerOf(t, raw)), "[API key]")
					require.NotContains(t, raw, "4417")
				})
			}
		})
	})

	t.Run("review", func(t *testing.T) {
		const localOpenAI = "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=llama3.1\nEMOD_AI_ENDPOINT=http://localhost:11434/v1\n"
		const twoFindingsAboveTheThreshold = `{"findings": [
			{"rule_id": "ai/hollow-event", "message": "event \"PaymentTaken\" names a step of the code", "element": {"kind": "event", "name": "PaymentTaken", "scope": "Take Payment"}, "severity": "info", "confidence": 0.95, "direction": "name the fact that the business records", "evidence": "the event repeats the name of its command"},
			{"rule_id": "ai/weak-naming", "message": "slice \"Take Payment\" does not say what is paid", "element": {"kind": "slice", "name": "Take Payment", "scope": ""}, "severity": "info", "confidence": 0.5, "direction": "name the slice after the invoice it settles", "evidence": "the slice has no description"},
			{"rule_id": "ai/missing-event", "message": "command \"TakePayment\" has only the success event \"PaymentTaken\"", "element": {"kind": "command", "name": "TakePayment", "scope": ""}, "severity": "warning", "confidence": 0.9, "direction": "add an event such as PaymentDeclined", "evidence": "a card payment can fail, and no event records it"}
		]}`

		t.Run("answers the findings above the threshold, the threshold, the number of findings below it and the tokens of the review", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: twoFindingsAboveTheThreshold, Usage: llm.Usage{InputTokens: 2400, OutputTokens: 310}})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := reviewOf(t, service, reviewRequestOf(t, paymentSource, "billing.emod"))

			require.Equal(t, reviewAnswer{
				Findings: []findingAnswer{
					{
						File: "billing.emod", Line: 9, Column: 15, Severity: "warning", RuleName: "ai/missing-event",
						Message:    `command "TakePayment" has only the success event "PaymentTaken"`,
						Confidence: 0.9, Direction: "add an event such as PaymentDeclined", Evidence: "a card payment can fail, and no event records it",
						Element: elementAnswer{Kind: "command", Name: "TakePayment"}, NodeLine: 9, NodeColumn: 15,
					},
					{
						File: "billing.emod", Line: 15, Column: 13, Severity: "info", RuleName: "ai/hollow-event",
						Message:    `event "PaymentTaken" names a step of the code`,
						Confidence: 0.95, Direction: "name the fact that the business records", Evidence: "the event repeats the name of its command",
						Element: elementAnswer{Kind: "event", Name: "PaymentTaken", Scope: "Take Payment"}, NodeLine: 15, NodeColumn: 13,
					},
				},
				Threshold:      0.7,
				BelowThreshold: 1,
				Usage:          &usageAnswer{InputTokens: 2400, OutputTokens: 310},
			}, answer)
		})

		t.Run("answers exactly the keys findings, threshold, below_threshold and usage, and on each finding the keys of a diagnostic of the viewer's parse with confidence, direction, evidence, element, node_line and node_column", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: twoFindingsAboveTheThreshold})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			raw := service.Review(context.Background(), reviewRequestOf(t, paymentSource, "billing.emod"))

			var keys map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(raw), &keys))
			require.ElementsMatch(t, []string{"findings", "threshold", "below_threshold", "usage"}, mapKeys(keys))
			var findings []map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(keys["findings"], &findings))
			require.Len(t, findings, 2)
			findingKeys := append(keysOfALintDiagnosticOfTheViewersParse(t), "confidence", "direction", "evidence", "element", "node_line", "node_column")
			for _, finding := range findings {
				require.ElementsMatch(t, findingKeys, mapKeys(finding))
				var element map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(finding["element"], &element))
				require.ElementsMatch(t, []string{"kind", "name", "scope"}, mapKeys(element))
			}
		})

		t.Run("answers on a finding on a spec the place of the name of its slice as the place of its node, and on a finding on an invariant of an aggregate the place of the name of the aggregate", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: `{"findings": [
				{"rule_id": "ai/spec-history-gap", "message": "spec \"takes a payment\" has no history", "element": {"kind": "spec", "name": "takes a payment", "scope": "Take Payment"}, "severity": "info", "confidence": 0.8, "direction": "give the spec a history", "evidence": "the spec has no given"},
				{"rule_id": "ai/unstated-invariant", "message": "invariant \"PositiveAmount\" leaves out refunds", "element": {"kind": "invariant", "name": "PositiveAmount", "scope": "Payment"}, "severity": "warning", "confidence": 0.9, "direction": "state the rule of a refund", "evidence": "a refund takes a negative amount"}
			]}`})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := reviewOf(t, service, reviewRequestOf(t, paymentWithASpecAndAnInvariant, "billing.emod"))

			require.Equal(t, []findingAnswer{
				{
					File: "billing.emod", Line: 9, Column: 7, Severity: "warning", RuleName: "ai/unstated-invariant",
					Message:    `invariant "PositiveAmount" leaves out refunds`,
					Confidence: 0.9, Direction: "state the rule of a refund", Evidence: "a refund takes a negative amount",
					Element: elementAnswer{Kind: "invariant", Name: "PositiveAmount", Scope: "Payment"}, NodeLine: 7, NodeColumn: 13,
				},
				{
					File: "billing.emod", Line: 29, Column: 12, Severity: "info", RuleName: "ai/spec-history-gap",
					Message:    `spec "takes a payment" has no history`,
					Confidence: 0.8, Direction: "give the spec a history", Evidence: "the spec has no given",
					Element: elementAnswer{Kind: "spec", Name: "takes a payment", Scope: "Take Payment"}, NodeLine: 12, NodeColumn: 11,
				},
			}, answer.Findings)
		})

		t.Run("answers an empty list and not null for a review with no finding", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: `{"findings": []}`})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			raw := service.Review(context.Background(), reviewRequestOf(t, paymentSource, "billing.emod"))

			var keys map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(raw), &keys))
			require.JSONEq(t, `[]`, string(keys["findings"]))
		})

		t.Run("names the file input.emod in each finding of a request with no file name, as the viewer's parse names pasted source", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: twoFindingsAboveTheThreshold})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)
			request, err := json.Marshal(map[string]string{"source": paymentSource})
			require.NoError(t, err)

			answer := reviewOf(t, service, string(request))

			require.Len(t, answer.Findings, 2)
			for _, finding := range answer.Findings {
				require.Equal(t, "input.emod", finding.File)
			}
			require.Contains(t, model.Requests()[0].Messages[0].Content, "input.emod")
		})

		t.Run("reads the configuration at the call", func(t *testing.T) {
			path := configFileInHome(t, "")
			model := llm.NewFake(llm.Response{Text: `{"findings": []}`})
			connection := &connection{model: model}
			service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)
			require.NoError(t, os.WriteFile(path, []byte(localOpenAI), 0o600))

			answer := reviewOf(t, service, reviewRequestOf(t, paymentSource, "billing.emod"))

			require.Empty(t, answer.Error)
			require.Equal(t, []config.Config{{
				Provider:   "openai",
				Model:      "llama3.1",
				CheapModel: "llama3.1",
				Effort:     llm.EffortMedium,
				Endpoint:   "http://localhost:11434/v1",
			}}, connection.configs)
		})

		t.Run("sends the model the source and the diagnostics of the checks with the file name of the request", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: `{"findings": []}`})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)
			warnedSource := strings.ReplaceAll(paymentSource, "PaymentTaken", "PaymentUpdated")

			reviewOf(t, service, reviewRequestOf(t, warnedSource, "march-payments.emod"))

			require.Len(t, model.Requests(), 1)
			content := model.Requests()[0].Messages[0].Content
			require.Contains(t, content, `event "PaymentUpdated" {`)
			require.Contains(t, content, "march-payments.emod")
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name    string
				config  string
				request func(t *testing.T) string
				refusal string
			}{
				{name: "no AI configured", config: "", request: func(t *testing.T) string {
					return reviewRequestOf(t, paymentSource, "billing.emod")
				}, refusal: "AI is not configured"},
				{name: "the anthropic provider with no API key", config: "EMOD_AI_PROVIDER=anthropic\n", request: func(t *testing.T) string {
					return reviewRequestOf(t, paymentSource, "billing.emod")
				}, refusal: "an API key is required"},
				{name: "a request with a key that the service does not read", config: localOpenAI, request: func(*testing.T) string {
					return `{"source": "emod = 1\n", "filename": "billing.emod", "threshold": 0.5}`
				}, refusal: "reading the review request"},
				{name: "a request that is not valid JSON", config: localOpenAI, request: func(*testing.T) string {
					return `{"source": "emod = 1\n"`
				}, refusal: "reading the review request"},
				{name: "an empty source", config: localOpenAI, request: func(t *testing.T) string {
					return reviewRequestOf(t, "", "billing.emod")
				}, refusal: "the model source is empty"},
				{name: "a source of spaces", config: localOpenAI, request: func(t *testing.T) string {
					return reviewRequestOf(t, "\n  \t\n", "billing.emod")
				}, refusal: "the model source is empty"},
			}

			for _, tc := range cases {
				t.Run("answers the error envelope for "+tc.name+" and connects to no model", func(t *testing.T) {
					configFileInHome(t, tc.config)
					model := llm.NewFake(llm.Response{Text: `{"findings": []}`})
					connection := &connection{model: model}
					service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

					answer := reviewOf(t, service, tc.request(t))

					require.Contains(t, answer.Error, tc.refusal)
					require.Equal(t, reviewAnswer{Error: answer.Error}, answer)
					require.Empty(t, connection.configs)
					require.Empty(t, model.Requests())
				})
			}
		})

		t.Run("errors", func(t *testing.T) {
			t.Run("answers the error envelope of a connection that fails", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{err: errors.New("no model for the OpenAI-compatible API")}).connect, nil, nil)

				answer := reviewOf(t, service, reviewRequestOf(t, paymentSource, "billing.emod"))

				require.Equal(t, reviewAnswer{Error: "no model for the OpenAI-compatible API"}, answer)
			})

			t.Run("answers the error envelope of a model call that fails, with no finding and no tokens", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewBroken().WithError(errors.New("the provider is unavailable")).WithUsage(llm.Usage{InputTokens: 300, OutputTokens: 5})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := reviewOf(t, service, reviewRequestOf(t, paymentSource, "billing.emod"))

				require.Equal(t, reviewAnswer{Error: "the provider is unavailable"}, answer)
			})
		})

		t.Run("deadline", func(t *testing.T) {
			t.Run("answers that the provider did not answer when the model does not answer in five minutes", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					start := time.Now()

					answer := reviewOf(t, service, reviewRequestOf(t, paymentSource, "billing.emod"))

					require.Equal(t, reviewAnswer{Error: "the provider did not answer in 5m0s"}, answer)
					require.Equal(t, 5*time.Minute, time.Since(start))
				})
			})

			t.Run("stops the call when its context is cancelled before the deadline", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					request := reviewRequestOf(t, paymentSource, "billing.emod")
					ctx, cancel := context.WithCancel(context.Background())
					answered := make(chan string, 1)
					go func() { answered <- service.Review(ctx, request) }()
					synctest.Wait()

					cancel()
					answer := reviewAnswerOf(t, <-answered)

					require.Equal(t, reviewAnswer{Error: "context canceled"}, answer)
				})
			})
		})

		t.Run("hides the API key", func(t *testing.T) {
			cases := []struct {
				name  string
				model llm.Model
				shown func(t *testing.T, answer reviewAnswer) string
			}{
				{name: "that the model writes in a finding", model: llm.NewFake(llm.Response{Text: `{"findings": [{"rule_id": "ai/other", "message": "the key sk-ant-key-4417 is in the model", "element": {"kind": "command", "name": "TakePayment", "scope": ""}, "severity": "warning", "confidence": 0.9, "direction": "remove sk-ant-key-4417", "evidence": "sk-ant-key-4417"}]}`}), shown: func(t *testing.T, answer reviewAnswer) string {
					require.Len(t, answer.Findings, 1)
					return answer.Findings[0].Message + answer.Findings[0].Direction + answer.Findings[0].Evidence
				}},
				{name: "in the error of a failed call", model: llm.NewBroken().WithError(errors.New("the gateway refused the key sk-ant-key-4417")), shown: func(_ *testing.T, answer reviewAnswer) string {
					return answer.Error
				}},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
					service := desktop.NewAIService(environment(map[string]string{"ANTHROPIC_API_KEY": "sk-ant-key-4417"}), (&connection{model: tc.model}).connect, nil, nil)

					raw := service.Review(context.Background(), reviewRequestOf(t, paymentSource, "billing.emod"))

					require.Contains(t, tc.shown(t, reviewAnswerOf(t, raw)), "[API key]")
					require.NotContains(t, raw, "4417")
				})
			}
		})
	})

	t.Run("move findings", func(t *testing.T) {
		findingOnPaymentTaken := findingAnswer{
			File: "billing.emod", Line: 15, Column: 13, Severity: "info", RuleName: "ai/hollow-event",
			Message:    `event "PaymentTaken" names a step of the code`,
			Confidence: 0.95, Direction: "name the fact that the business records", Evidence: "the event repeats the name of its command",
			Element: elementAnswer{Kind: "event", Name: "PaymentTaken", Scope: "Take Payment"}, NodeLine: 15, NodeColumn: 13,
		}
		findingOnTakePayment := findingAnswer{
			File: "billing.emod", Line: 9, Column: 15, Severity: "warning", RuleName: "ai/missing-event",
			Message:    `command "TakePayment" has only the success event "PaymentTaken"`,
			Confidence: 0.9, Direction: "add an event such as PaymentDeclined", Evidence: "a card payment can fail, and no event records it",
			Element: elementAnswer{Kind: "command", Name: "TakePayment"}, NodeLine: 9, NodeColumn: 15,
		}
		twoLinesAbovePaymentTaken := strings.Replace(paymentSource, "      event \"PaymentTaken\" {", "      # taken once\n      # never refunded\n      event \"PaymentTaken\" {", 1)

		t.Run("moves a finding two lines down when two lines are added above its element, and keeps every other key as it was sent, with AI not configured and no model", func(t *testing.T) {
			configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))

			answer := movedOf(t, service, moveRequestOf(t, twoLinesAbovePaymentTaken, "billing.emod", []findingAnswer{findingOnTakePayment, findingOnPaymentTaken}))

			moved := findingOnPaymentTaken
			moved.Line = 17
			moved.NodeLine = 17
			require.Equal(t, moveAnswer{Findings: []findingAnswer{findingOnTakePayment, moved}}, answer)
		})

		t.Run("moves a finding to the column of its element when the declaration moves sideways", func(t *testing.T) {
			configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))
			indented := strings.Replace(paymentSource, "      event \"PaymentTaken\" {", "         event \"PaymentTaken\" {", 1)

			answer := movedOf(t, service, moveRequestOf(t, indented, "billing.emod", []findingAnswer{findingOnPaymentTaken}))

			moved := findingOnPaymentTaken
			moved.Column = 16
			moved.NodeColumn = 16
			require.Equal(t, moveAnswer{Findings: []findingAnswer{moved}}, answer)
		})

		t.Run("answers the place of the node of each finding in the new text, and not the place that the page sends", func(t *testing.T) {
			configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))
			twoLinesAboveTheSlice := strings.Replace(paymentWithASpecAndAnInvariant, "    slice \"Take Payment\" {", "    # taken once\n    # never refunded\n    slice \"Take Payment\" {", 1)
			onTheSpec := findingAnswer{
				File: "billing.emod", Line: 29, Column: 12, Severity: "info", RuleName: "ai/spec-history-gap",
				Message: `spec "takes a payment" has no history`, Confidence: 0.8,
				Element: elementAnswer{Kind: "spec", Name: "takes a payment", Scope: "Take Payment"}, NodeLine: 29, NodeColumn: 12,
			}
			onTheInvariant := findingAnswer{
				File: "billing.emod", Line: 9, Column: 7, Severity: "warning", RuleName: "ai/unstated-invariant",
				Message: `invariant "PositiveAmount" leaves out refunds`, Confidence: 0.9,
				Element: elementAnswer{Kind: "invariant", Name: "PositiveAmount", Scope: "Payment"}, NodeLine: 3, NodeColumn: 1,
			}

			answer := movedOf(t, service, moveRequestOf(t, twoLinesAboveTheSlice, "billing.emod", []findingAnswer{onTheSpec, onTheInvariant}))

			movedSpec := onTheSpec
			movedSpec.Line = 31
			movedSpec.NodeLine = 14
			movedSpec.NodeColumn = 11
			keptInvariant := onTheInvariant
			keptInvariant.NodeLine = 7
			keptInvariant.NodeColumn = 13
			require.Equal(t, moveAnswer{Findings: []findingAnswer{keptInvariant, movedSpec}}, answer)
		})

		t.Run("leaves out a finding whose element the source no longer declares", func(t *testing.T) {
			configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))
			renamed := strings.ReplaceAll(paymentSource, "PaymentTaken", "PaymentRecorded")

			answer := movedOf(t, service, moveRequestOf(t, renamed, "billing.emod", []findingAnswer{findingOnPaymentTaken, findingOnTakePayment}))

			require.Equal(t, moveAnswer{Findings: []findingAnswer{findingOnTakePayment}}, answer)
		})

		t.Run("leaves out a finding whose element the source declares two times with no scope that picks one, and keeps one whose scope picks one", func(t *testing.T) {
			configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))
			secondSlice := strings.Replace(paymentSource, "    }\n  }\n}\n", "    }\n\n    slice \"Retake Payment\" {\n      event \"PaymentTaken\" {\n      }\n    }\n  }\n}\n", 1)
			withNoScope := findingOnPaymentTaken
			withNoScope.Element.Scope = ""
			withNoScope.Message = "no scope picks this event"

			answer := movedOf(t, service, moveRequestOf(t, secondSlice, "billing.emod", []findingAnswer{withNoScope, findingOnPaymentTaken}))

			require.Equal(t, moveAnswer{Findings: []findingAnswer{findingOnPaymentTaken}}, answer)
		})

		t.Run("lists the findings in the order of their place in the source", func(t *testing.T) {
			configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))
			onTheSlice := findingAnswer{
				File: "billing.emod", Line: 8, Column: 11, Severity: "info", RuleName: "ai/weak-naming",
				Message: `slice "Take Payment" does not say what is paid`, Confidence: 0.8,
				Element: elementAnswer{Kind: "slice", Name: "Take Payment"}, NodeLine: 8, NodeColumn: 11,
			}

			answer := movedOf(t, service, moveRequestOf(t, paymentSource, "billing.emod", []findingAnswer{findingOnPaymentTaken, findingOnTakePayment, onTheSlice}))

			require.Equal(t, moveAnswer{Findings: []findingAnswer{onTheSlice, findingOnTakePayment, findingOnPaymentTaken}}, answer)
		})

		t.Run("names the file of the request in each finding", func(t *testing.T) {
			configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))

			answer := movedOf(t, service, moveRequestOf(t, paymentSource, "march-payments.emod", []findingAnswer{findingOnTakePayment, findingOnPaymentTaken}))

			require.Len(t, answer.Findings, 2)
			for _, moved := range answer.Findings {
				require.Equal(t, "march-payments.emod", moved.File)
			}
		})

		t.Run("names the file input.emod in each finding of a request with no file name, as the viewer's parse names pasted source", func(t *testing.T) {
			configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))

			answer := movedOf(t, service, moveRequestOf(t, paymentSource, "", []findingAnswer{findingOnTakePayment, findingOnPaymentTaken}))

			require.Len(t, answer.Findings, 2)
			for _, moved := range answer.Findings {
				require.Equal(t, "input.emod", moved.File)
			}
		})

		t.Run("answers an empty list and not null for a request with no findings", func(t *testing.T) {
			configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))

			raw := service.MoveFindings(moveRequestOf(t, paymentSource, "billing.emod", []findingAnswer{}))

			require.JSONEq(t, `{"findings": []}`, raw)
		})

		t.Run("answers the error envelope and moves no finding for a source that does not parse", func(t *testing.T) {
			configFileInHome(t, "")
			service := serviceWithNoModel(t, environment(map[string]string{}))
			oneUnknownAttribute := strings.Replace(paymentSource, "      command \"TakePayment\" {\n", "      command \"TakePayment\" {\n        colour = 3\n", 1)

			answer := movedOf(t, service, moveRequestOf(t, oneUnknownAttribute, "billing.emod", []findingAnswer{findingOnTakePayment}))

			require.Empty(t, answer.Findings)
			require.Contains(t, answer.Error, "billing.emod:10")
			require.Contains(t, answer.Error, "colour")
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name    string
				request string
				refusal string
			}{
				{name: "a request with a key that the service does not read", request: `{"source": "emod = 1\n", "filename": "billing.emod", "findings": [], "threshold": 0.5}`, refusal: "reading the move request"},
				{name: "a finding with a key that a finding of a review does not have", request: `{"source": "emod = 1\n", "filename": "billing.emod", "findings": [{"line": 3, "accepted": true}]}`, refusal: "reading the move request"},
				{name: "a request that is not valid JSON", request: `{"source": "emod = 1\n"`, refusal: "reading the move request"},
				{name: "an empty source", request: `{"source": "", "filename": "billing.emod", "findings": [{"line": 9}]}`, refusal: "the model source is empty"},
				{name: "a source of spaces", request: `{"source": "\n  \t\n", "filename": "billing.emod", "findings": [{"line": 9}]}`, refusal: "the model source is empty"},
			}

			for _, tc := range cases {
				t.Run("answers the error envelope for "+tc.name, func(t *testing.T) {
					configFileInHome(t, "")
					service := serviceWithNoModel(t, environment(map[string]string{}))

					answer := movedOf(t, service, tc.request)

					require.Equal(t, moveAnswer{Error: answer.Error}, answer)
					require.Contains(t, answer.Error, tc.refusal)
				})
			}
		})
	})

	t.Run("questions", func(t *testing.T) {
		const localOpenAI = "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=llama3.1\nEMOD_AI_ENDPOINT=http://localhost:11434/v1\n"

		t.Run("answers the questions of the model in order, each with its number, topic, text and lettered choices, and the tokens of the call", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{
				Text: `{"questions": [
					{"topic": "external-systems", "text": "How does an email reach the system?", "choices": ["The mail provider sends each email", "A person forwards each email"]},
					{"topic": "failures", "text": "What happens to an email that the system cannot classify?", "choices": ["An agent classifies it", "The system asks the sender", "The system drops it", "The system files it as a question"]}
				]}`,
				Usage: llm.Usage{InputTokens: 700, OutputTokens: 90},
			})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := questionnaireOf(t, service, questionsRequestOf(t, emailDescription))

			require.Equal(t, questionnaireAnswer{
				Questions: []askedQuestion{
					{Number: 1, Topic: "external-systems", Text: "How does an email reach the system?", Choices: []offeredChoice{
						{Letter: "A", Text: "The mail provider sends each email"},
						{Letter: "B", Text: "A person forwards each email"},
					}},
					{Number: 2, Topic: "failures", Text: "What happens to an email that the system cannot classify?", Choices: []offeredChoice{
						{Letter: "A", Text: "An agent classifies it"},
						{Letter: "B", Text: "The system asks the sender"},
						{Letter: "C", Text: "The system drops it"},
						{Letter: "D", Text: "The system files it as a question"},
					}},
				},
				Usage: &usageAnswer{InputTokens: 700, OutputTokens: 90},
			}, answer)
		})

		t.Run("sends the model a user turn that holds the description and no model source", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: `{"questions": []}`})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			questionnaireOf(t, service, questionsRequestOf(t, emailDescription))

			require.Len(t, model.Requests(), 1)
			require.Equal(t, []llm.Message{{Role: "user", Content: emailDescription}}, model.Requests()[0].Messages)
		})

		t.Run("answers exactly the keys questions and usage, the keys number, topic, text and choices on each question, and letter and text on each choice", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: `{"questions": [{"topic": "order", "text": "Does an agent check each classification?", "choices": ["Yes", "No"]}]}`})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			raw := service.GenerateQuestions(context.Background(), questionsRequestOf(t, emailDescription))

			var keys map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(raw), &keys))
			require.ElementsMatch(t, []string{"questions", "usage"}, mapKeys(keys))
			var questions []map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(keys["questions"], &questions))
			require.Len(t, questions, 1)
			require.ElementsMatch(t, []string{"number", "topic", "text", "choices"}, mapKeys(questions[0]))
			var choices []map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(questions[0]["choices"], &choices))
			require.Len(t, choices, 2)
			for _, choice := range choices {
				require.ElementsMatch(t, []string{"letter", "text"}, mapKeys(choice))
			}
		})

		t.Run("answers an empty list and not null for a model that asks no question", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: `{"questions": []}`})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			raw := service.GenerateQuestions(context.Background(), questionsRequestOf(t, emailDescription))

			var keys map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(raw), &keys))
			require.JSONEq(t, `[]`, string(keys["questions"]))
		})

		t.Run("answers an empty list and not null for a question with no choice", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: `{"questions": [{"topic": "boundaries", "text": "Who works a support case after it opens?", "choices": []}]}`})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			raw := service.GenerateQuestions(context.Background(), questionsRequestOf(t, emailDescription))

			var questions struct {
				Questions []map[string]json.RawMessage `json:"questions"`
			}
			require.NoError(t, json.Unmarshal([]byte(raw), &questions))
			require.Len(t, questions.Questions, 1)
			require.JSONEq(t, `[]`, string(questions.Questions[0]["choices"]))
		})

		t.Run("connects with the configuration that the config file names at the call", func(t *testing.T) {
			path := configFileInHome(t, "")
			model := llm.NewFake(llm.Response{Text: `{"questions": []}`})
			connection := &connection{model: model}
			service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)
			require.NoError(t, os.WriteFile(path, []byte(localOpenAI+"EMOD_AI_EFFORT=low\n"), 0o600))

			answer := questionnaireOf(t, service, questionsRequestOf(t, emailDescription))

			require.Empty(t, answer.Error)
			require.Equal(t, []config.Config{{
				Provider:   "openai",
				Model:      "llama3.1",
				CheapModel: "llama3.1",
				Effort:     llm.EffortLow,
				Endpoint:   "http://localhost:11434/v1",
			}}, connection.configs)
		})

		t.Run("gives the progress listener no report during the questions", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: `{"questions": [{"topic": "order", "text": "Does an agent check each classification?", "choices": ["Yes", "No"]}]}`})
			progress := &heardProgress{}
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, progress)

			answer := questionnaireOf(t, service, questionsRequestOf(t, emailDescription))

			require.Len(t, answer.Questions, 1)
			require.Empty(t, progress.reports)
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name    string
				config  string
				request func(t *testing.T) string
				refusal string
			}{
				{name: "no AI configured", config: "", request: func(t *testing.T) string {
					return questionsRequestOf(t, emailDescription)
				}, refusal: "AI is not configured"},
				{name: "the anthropic provider with no API key", config: "EMOD_AI_PROVIDER=anthropic\n", request: func(t *testing.T) string {
					return questionsRequestOf(t, emailDescription)
				}, refusal: "an API key is required"},
				{name: "a request with a key that the service does not read", config: localOpenAI, request: func(*testing.T) string {
					return `{"description": "Customers email us.", "source": "emod = 1\n"}`
				}, refusal: "reading the description"},
				{name: "a description that is not a string", config: localOpenAI, request: func(*testing.T) string {
					return `{"description": ["Customers email us."]}`
				}, refusal: "reading the description"},
				{name: "a request that is not valid JSON", config: localOpenAI, request: func(*testing.T) string {
					return `{"description": "Customers email us."`
				}, refusal: "reading the description"},
				{name: "an empty description", config: localOpenAI, request: func(t *testing.T) string {
					return questionsRequestOf(t, "")
				}, refusal: "the description is empty"},
				{name: "a description of spaces", config: localOpenAI, request: func(t *testing.T) string {
					return questionsRequestOf(t, " \n\t")
				}, refusal: "the description is empty"},
			}

			for _, tc := range cases {
				t.Run("answers the error envelope for "+tc.name+" and connects to no model", func(t *testing.T) {
					configFileInHome(t, tc.config)
					model := llm.NewFake(llm.Response{Text: `{"questions": []}`})
					connection := &connection{model: model}
					service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

					answer := questionnaireOf(t, service, tc.request(t))

					require.Contains(t, answer.Error, tc.refusal)
					require.Equal(t, questionnaireAnswer{Error: answer.Error}, answer)
					require.Empty(t, connection.configs)
					require.Empty(t, model.Requests())
				})
			}
		})

		t.Run("errors", func(t *testing.T) {
			t.Run("answers the error envelope of a connection that fails", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{err: errors.New("no model for the OpenAI-compatible API")}).connect, nil, nil)

				answer := questionnaireOf(t, service, questionsRequestOf(t, emailDescription))

				require.Equal(t, questionnaireAnswer{Error: "no model for the OpenAI-compatible API"}, answer)
			})

			t.Run("answers the error and the tokens of a model call that fails", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewBroken().WithError(errors.New("the provider is unavailable")).WithUsage(llm.Usage{InputTokens: 300, OutputTokens: 5})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := questionnaireOf(t, service, questionsRequestOf(t, emailDescription))

				require.Equal(t, questionnaireAnswer{Error: "the provider is unavailable", Usage: &usageAnswer{InputTokens: 300, OutputTokens: 5}}, answer)
			})

			t.Run("answers the error and the tokens of an answer that does not fit the form of the questions", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(llm.Response{Text: `{"questions": "none"}`, Usage: llm.Usage{InputTokens: 400, OutputTokens: 20}})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := questionnaireOf(t, service, questionsRequestOf(t, emailDescription))

				require.Contains(t, answer.Error, "does not fit the form of the questions")
				require.Equal(t, questionnaireAnswer{Error: answer.Error, Usage: &usageAnswer{InputTokens: 400, OutputTokens: 20}}, answer)
			})
		})

		t.Run("deadline", func(t *testing.T) {
			t.Run("answers that the provider did not answer when the model does not answer in five minutes", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					start := time.Now()

					answer := questionnaireOf(t, service, questionsRequestOf(t, emailDescription))

					require.Equal(t, questionnaireAnswer{Error: "the provider did not answer in 5m0s", Usage: &usageAnswer{}}, answer)
					require.Equal(t, 5*time.Minute, time.Since(start))
				})
			})

			t.Run("stops the call when its context is cancelled before the deadline", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					request := questionsRequestOf(t, emailDescription)
					ctx, cancel := context.WithCancel(context.Background())
					answered := make(chan string, 1)
					go func() { answered <- service.GenerateQuestions(ctx, request) }()
					synctest.Wait()

					cancel()
					answer := questionnaireAnswerOf(t, <-answered)

					require.Equal(t, questionnaireAnswer{Error: "context canceled", Usage: &usageAnswer{}}, answer)
				})
			})
		})

		t.Run("hides the API key", func(t *testing.T) {
			cases := []struct {
				name  string
				model llm.Model
				shown func(questionnaireAnswer) string
			}{
				{name: "that the model writes in a question", model: llm.NewFake(llm.Response{Text: `{"questions": [{"topic": "order", "text": "Is sk-ant-key-4417 your key?", "choices": []}]}`}), shown: func(answer questionnaireAnswer) string {
					return answer.Questions[0].Text
				}},
				{name: "in the error of a failed call", model: llm.NewBroken().WithError(errors.New("the gateway refused the key sk-ant-key-4417")), shown: func(answer questionnaireAnswer) string {
					return answer.Error
				}},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
					service := desktop.NewAIService(environment(map[string]string{"ANTHROPIC_API_KEY": "sk-ant-key-4417"}), (&connection{model: tc.model}).connect, nil, nil)

					raw := service.GenerateQuestions(context.Background(), questionsRequestOf(t, emailDescription))

					require.Contains(t, tc.shown(questionnaireAnswerOf(t, raw)), "[API key]")
					require.NotContains(t, raw, "4417")
				})
			}
		})
	})

	t.Run("draft", func(t *testing.T) {
		const localOpenAI = "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=llama3.1\nEMOD_AI_ENDPOINT=http://localhost:11434/v1\n"

		t.Run("answers the draft of the model with its source, its attempts, its assumptions and rules in order, no diagnostic, and the tokens of every call, with no progress listener", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(
				llm.Response{Text: "```emod\n" + processedLibraryDraft + "```\n", Usage: llm.Usage{InputTokens: 1500, OutputTokens: 600}},
				llm.Response{Text: "```emod\n" + libraryDraft + "```\n", Usage: llm.Usage{InputTokens: 2100, OutputTokens: 650}},
			)
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := draftOf(t, service, draftRequestOf(t, libraryDescription, libraryQuestions(), []answerGiven{{Number: 1, Letter: "B"}}))

			require.Equal(t, draftAnswer{
				Source:    libraryDraft,
				SVG:       answer.SVG,
				Converged: true,
				Attempts:  2,
				Assumptions: []string{
					"A member borrows each copy at the desk.",
					"Nobody reserves a copy before a member borrows it.",
				},
				Rules: []ruleAnswer{
					{Slice: "Borrow Copy", Text: "a member holds at most five copies at one time."},
					{Slice: "Borrowed Copies", Text: "a copy stays on the list until the member returns it."},
				},
				Diagnostics: []recordAnswer{},
				Usage:       &usageAnswer{InputTokens: 3600, OutputTokens: 1250},
			}, answer)
		})

		t.Run("sends the model a user turn that holds the description, each answered question with its answer, and each open question with its choices", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			model := llm.NewFake(llm.Response{Text: "```emod\n" + libraryDraft + "```\n"})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			draftOf(t, service, draftRequestOf(t, libraryDescription, libraryQuestions(), []answerGiven{
				{Number: 1, Letter: "B"},
				{Number: 2, Text: "Up to five copies"},
			}))

			require.Len(t, model.Requests(), 1)
			turn := model.Requests()[0].Messages[0].Content
			for _, sent := range []string{
				libraryDescription,
				"Who records a loan at the desk?", "The member scans the copy at a kiosk",
				"How many copies can a member hold at one time?", "Up to five copies",
				"What happens when a member returns a copy late?", "The library charges a fine", "Nothing happens",
			} {
				require.Contains(t, turn, sent)
			}
			for _, notSent := range []string{"A librarian scans the copy", "Up to three copies", "Any number of copies"} {
				require.NotContains(t, turn, notSent)
			}
		})

		t.Run("drafts a request with no questions and no answers", func(t *testing.T) {
			cases := []struct {
				name    string
				request string
			}{
				{name: "with neither key", request: `{"description": "` + libraryDescription + `"}`},
				{name: "with two empty lists", request: `{"description": "` + libraryDescription + `", "questions": [], "answers": []}`},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					configFileInHome(t, localOpenAI)
					model := llm.NewFake(llm.Response{Text: "```emod\n" + libraryDraft + "```\n"})
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

					answer := draftOf(t, service, tc.request)

					require.Empty(t, answer.Error)
					require.True(t, answer.Converged)
					require.Equal(t, libraryDraft, answer.Source)
				})
			}
		})

		t.Run("answers converged false, the diagnostics of the last of four attempts as records with their rule names, and the source as the model wrote it, for a draft that does not pass the check", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			failing := llm.Response{Text: "```emod\n" + processedLibraryDraft + "```\n", Usage: llm.Usage{InputTokens: 10, OutputTokens: 2}}
			lent := llm.Response{Text: "```emod\n" + lentLibraryDraft + "```\n", Usage: llm.Usage{InputTokens: 10, OutputTokens: 2}}
			model := llm.NewFake(failing, failing, failing, lent)
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

			require.False(t, answer.Converged)
			require.Equal(t, 4, answer.Attempts)
			require.Equal(t, lentLibraryDraft, answer.Source)
			require.ElementsMatch(t, []recordAnswer{
				{File: "generated.emod", Line: 31, Severity: "error", Message: `event "CopyLent" does not exist`},
				{File: "generated.emod", Line: 14, Rule: "command-past-tense", Severity: "warning", Message: `command "CopyProcessed" appears to be past tense; commands should use imperative form (e.g. PlaceOrder, not OrderPlaced)`},
			}, answer.Diagnostics)
			require.Equal(t, &usageAnswer{InputTokens: 40, OutputTokens: 8}, answer.Usage)
			require.Len(t, model.Requests(), 4)
		})

		t.Run("drafts at the high effort, whatever effort the settings name, and connects with the configuration that the config file names at the call", func(t *testing.T) {
			path := configFileInHome(t, "")
			model := llm.NewFake(
				llm.Response{Text: "```emod\n" + processedLibraryDraft + "```\n"},
				llm.Response{Text: "```emod\n" + libraryDraft + "```\n"},
			)
			connection := &connection{model: model}
			service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)
			require.NoError(t, os.WriteFile(path, []byte(localOpenAI+"EMOD_AI_EFFORT=low\n"), 0o600))

			answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

			require.Equal(t, 2, answer.Attempts)
			require.Equal(t, []config.Config{{
				Provider:   "openai",
				Model:      "llama3.1",
				CheapModel: "llama3.1",
				Effort:     llm.EffortLow,
				Endpoint:   "http://localhost:11434/v1",
			}}, connection.configs)
			require.Len(t, model.Requests(), 2)
			for _, request := range model.Requests() {
				require.Equal(t, llm.EffortHigh, request.Effort)
			}
		})

		t.Run("answers exactly the keys of a draft, with an empty list and not null for each list that the draft has no item of", func(t *testing.T) {
			configFileInHome(t, localOpenAI)
			uncommented := strings.NewReplacer(
				"# Assumption 1: A member borrows each copy at the desk.\n", "",
				"# Assumption 2: Nobody reserves a copy before a member borrows it.\n", "",
				"    # Rule: a member holds at most five copies at one time.\n", "",
				"    # Rule: a copy stays on the list until the member returns it.\n", "",
			).Replace(libraryDraft)
			model := llm.NewFake(llm.Response{Text: "```emod\n" + uncommented + "```\n"})
			service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

			raw := service.GenerateDraft(context.Background(), draftRequestOf(t, libraryDescription, nil, nil))

			var keys map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(raw), &keys))
			require.ElementsMatch(t, []string{"source", "svg", "converged", "attempts", "assumptions", "rules", "diagnostics", "usage"}, mapKeys(keys))
			require.JSONEq(t, `true`, string(keys["converged"]))
			for _, list := range []string{"assumptions", "rules", "diagnostics"} {
				require.JSONEq(t, `[]`, string(keys[list]), list)
			}
		})

		t.Run("layout", func(t *testing.T) {
			t.Run("answers a converged draft whose view comes before the slice that it reads from with the view moved after that slice, in the layout of emod fmt, with the comments that the answer names", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(llm.Response{Text: "```emod\n" + unarrangedLibraryDraft + "```\n"})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

				require.True(t, answer.Converged)
				require.Equal(t, libraryDraft, answer.Source)
				require.Equal(t, []string{
					"A member borrows each copy at the desk.",
					"Nobody reserves a copy before a member borrows it.",
				}, answer.Assumptions)
			})

			t.Run("names the rules of a converged draft in the order that the model wrote them", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(llm.Response{Text: "```emod\n" + unarrangedLibraryDraft + "```\n"})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

				require.Equal(t, []ruleAnswer{
					{Slice: "Borrowed Copies", Text: "a copy stays on the list until the member returns it."},
					{Slice: "Borrow Copy", Text: "a member holds at most five copies at one time."},
				}, answer.Rules)
			})

			t.Run("answers a converged source that passes the check, in the layout of emod fmt, with no slice that the arrange step moves", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(llm.Response{Text: "```emod\n" + unarrangedLibraryDraft + "```\n"})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

				require.Empty(t, oracle.Check(answer.Source, "library.emod"))
				parsed, diagnostics := oracle.Parse(answer.Source, "library.emod")
				require.Empty(t, diagnostics)
				require.Equal(t, answer.Source, formatter.Format(parsed))
				require.False(t, arrange.Model(parsed).Changed())
			})

			t.Run("answers a draft that did not converge with its source as the model wrote it, and no comment that it did not pass the check", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				unformatted := strings.ReplaceAll(unarrangedLibraryDraft, "BorrowCopy", "CopyProcessed")
				failing := llm.Response{Text: "```emod\n" + unformatted + "```\n"}
				model := llm.NewFake(failing, failing, failing, failing)
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				raw := service.GenerateDraft(context.Background(), draftRequestOf(t, libraryDescription, nil, nil))

				answer := draftAnswerOf(t, raw)
				require.False(t, answer.Converged)
				require.Equal(t, unformatted, answer.Source)
				require.NotContains(t, raw, "DRAFT DID NOT PASS THE CHECK")
			})

			t.Run("answers an empty source for a draft whose last answer holds no source, and no comment that it did not pass the check", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				empty := llm.Response{Text: "I could not draft it.\n```emod\n```\n"}
				model := llm.NewFake(empty, empty, empty, empty)
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				raw := service.GenerateDraft(context.Background(), draftRequestOf(t, libraryDescription, nil, nil))

				answer := draftAnswerOf(t, raw)
				require.False(t, answer.Converged)
				require.Empty(t, answer.Source)
				require.Equal(t, []recordAnswer{{File: "generated.emod", Line: 1, Severity: "error", Message: "the answer holds no emod source"}}, answer.Diagnostics)
				require.NotContains(t, raw, "DRAFT DID NOT PASS THE CHECK")
			})
		})

		t.Run("diagram", func(t *testing.T) {
			t.Run("answers the svg of a converged draft as one SVG document that names each command, view and event of the draft", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(llm.Response{Text: "```emod\n" + libraryDraft + "```\n"})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

				require.True(t, strings.HasPrefix(answer.SVG, "<svg "))
				require.True(t, strings.HasSuffix(strings.TrimSpace(answer.SVG), "</svg>"))
				require.Equal(t, 1, strings.Count(answer.SVG, "<svg "))
				require.Subset(t, labelTextsOf(svgLabelsOf(t, answer.SVG)), []string{"BorrowCopy", "CopyBorrowed", "BorrowedCopiesView"})
			})

			t.Run("draws the arranged source of a converged draft: the view that the arrange step moved is right of the event that it subscribes to", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(llm.Response{Text: "```emod\n" + unarrangedLibraryDraft + "```\n"})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

				labels := svgLabelsOf(t, answer.SVG)
				require.Greater(t, labelled(t, labels, "BorrowedCopiesView").x, labelled(t, labels, "CopyBorrowed").x)
			})

			t.Run("answers the svg of a draft that did not converge and that parses", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				lent := llm.Response{Text: "```emod\n" + lentLibraryDraft + "```\n"}
				model := llm.NewFake(lent, lent, lent, lent)
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

				require.False(t, answer.Converged)
				require.Subset(t, labelTextsOf(svgLabelsOf(t, answer.SVG)), []string{"CopyProcessed", "CopyBorrowed", "BorrowedCopiesView"})
			})

			t.Run("answers an empty svg", func(t *testing.T) {
				cases := []struct {
					name   string
					answer string
				}{
					{name: "for a draft whose source does not parse", answer: "```emod\nemod = 1\n\nmodel \"Library\" {\n```\n"},
					{name: "for a draft whose last answer holds no source", answer: "I could not draft it.\n```emod\n```\n"},
				}

				for _, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						configFileInHome(t, localOpenAI)
						failing := llm.Response{Text: tc.answer}
						model := llm.NewFake(failing, failing, failing, failing)
						service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

						raw := service.GenerateDraft(context.Background(), draftRequestOf(t, libraryDescription, nil, nil))

						var keys map[string]json.RawMessage
						require.NoError(t, json.Unmarshal([]byte(raw), &keys))
						require.JSONEq(t, `false`, string(keys["converged"]))
						require.JSONEq(t, `""`, string(keys["svg"]))
					})
				}
			})
		})

		t.Run("progress", func(t *testing.T) {
			t.Run("gives the listener a report of each attempt with the call number of the request: attempt 1 of 4 with the diagnostics of the first answer, then attempt 2 of 4 with none", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(
					llm.Response{Text: "```emod\n" + processedLibraryDraft + "```\n"},
					llm.Response{Text: "```emod\n" + libraryDraft + "```\n"},
				)
				progress := &heardProgress{}
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, progress)

				answer := draftOf(t, service, draftRequestOfCall(t, 7, libraryDescription))

				require.Equal(t, 2, answer.Attempts)
				require.JSONEq(t, `[
					{"call_number": 7, "attempt": 1, "max_attempts": 4, "added": [{
						"file": "generated.emod",
						"line": 14,
						"rule": "command-past-tense",
						"severity": "warning",
						"message": "command \"CopyProcessed\" appears to be past tense; commands should use imperative form (e.g. PlaceOrder, not OrderPlaced)"
					}]},
					{"call_number": 7, "attempt": 2, "max_attempts": 4, "added": []}
				]`, "["+strings.Join(progress.reports, ",")+"]")
			})

			t.Run("gives the listener no report for a call that fails before its first attempt ends", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				progress := &heardProgress{}
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewBroken()}).connect, nil, progress)

				answer := draftOf(t, service, draftRequestOfCall(t, 7, libraryDescription))

				require.Equal(t, llm.ErrBroken.Error(), answer.Error)
				require.Empty(t, progress.reports)
			})
		})

		t.Run("answers", func(t *testing.T) {
			cases := []struct {
				name    string
				answers []answerGiven
				refusal string
			}{
				{name: "an answer that names no question", answers: []answerGiven{{Number: 9, Letter: "A"}}, refusal: "an answer names question 9, and no question has that number"},
				{name: "two answers to one question", answers: []answerGiven{{Number: 1, Letter: "A"}, {Number: 1, Letter: "B"}}, refusal: "question 1 has more than one answer"},
				{name: "a letter that is not a choice of its question", answers: []answerGiven{{Number: 1, Letter: "E"}}, refusal: `question 1 has no choice "E"`},
				{name: "an answer with both a letter and a text", answers: []answerGiven{{Number: 1, Letter: "A", Text: "A librarian"}}, refusal: "the answer to question 1 has both a letter and a text"},
			}

			for _, tc := range cases {
				t.Run("answers the error of the generator for "+tc.name+", and the model gets no call", func(t *testing.T) {
					configFileInHome(t, localOpenAI)
					model := llm.NewFake(llm.Response{Text: "```emod\n" + libraryDraft + "```\n"})
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

					answer := draftOf(t, service, draftRequestOf(t, libraryDescription, libraryQuestions(), tc.answers))

					require.Equal(t, draftAnswer{Error: tc.refusal, Usage: &usageAnswer{}}, answer)
					require.Empty(t, model.Requests())
				})
			}
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name    string
				config  string
				request func(t *testing.T) string
				refusal string
			}{
				{name: "no AI configured", config: "", request: func(t *testing.T) string {
					return draftRequestOf(t, libraryDescription, nil, nil)
				}, refusal: "AI is not configured"},
				{name: "the anthropic provider with no API key", config: "EMOD_AI_PROVIDER=anthropic\n", request: func(t *testing.T) string {
					return draftRequestOf(t, libraryDescription, nil, nil)
				}, refusal: "an API key is required"},
				{name: "a request with a key that the service does not read", config: localOpenAI, request: func(*testing.T) string {
					return `{"description": "A member borrows copies.", "source": "emod = 1\n"}`
				}, refusal: "reading the draft request"},
				{name: "a question with a key that the service does not read", config: localOpenAI, request: func(*testing.T) string {
					return `{"description": "A member borrows copies.", "questions": [{"number": 1, "topic": "actors", "text": "Who lends a copy?", "choices": [], "answer": "A"}]}`
				}, refusal: "reading the draft request"},
				{name: "an answer with a key that the service does not read", config: localOpenAI, request: func(*testing.T) string {
					return `{"description": "A member borrows copies.", "answers": [{"number": 1, "choice": "A"}]}`
				}, refusal: "reading the draft request"},
				{name: "a call number that is not a number", config: localOpenAI, request: func(*testing.T) string {
					return `{"description": "A member borrows copies.", "call_number": "seven"}`
				}, refusal: "reading the draft request"},
				{name: "a request that is not valid JSON", config: localOpenAI, request: func(*testing.T) string {
					return `{"description": "A member borrows copies."`
				}, refusal: "reading the draft request"},
				{name: "an empty description", config: localOpenAI, request: func(t *testing.T) string {
					return draftRequestOf(t, "", nil, nil)
				}, refusal: "the description is empty"},
				{name: "a description of spaces", config: localOpenAI, request: func(t *testing.T) string {
					return draftRequestOf(t, " \n\t", nil, nil)
				}, refusal: "the description is empty"},
			}

			for _, tc := range cases {
				t.Run("answers the error envelope for "+tc.name+" and connects to no model", func(t *testing.T) {
					configFileInHome(t, tc.config)
					model := llm.NewFake(llm.Response{Text: "```emod\n" + libraryDraft + "```\n"})
					connection := &connection{model: model}
					service := desktop.NewAIService(environment(map[string]string{}), connection.connect, nil, nil)

					answer := draftOf(t, service, tc.request(t))

					require.Contains(t, answer.Error, tc.refusal)
					require.Equal(t, draftAnswer{Error: answer.Error}, answer)
					require.Empty(t, connection.configs)
					require.Empty(t, model.Requests())
				})
			}
		})

		t.Run("errors", func(t *testing.T) {
			t.Run("answers the error envelope of a connection that fails", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{err: errors.New("no model for the OpenAI-compatible API")}).connect, nil, nil)

				answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

				require.Equal(t, draftAnswer{Error: "no model for the OpenAI-compatible API"}, answer)
			})

			t.Run("answers the error and the tokens of both calls when the model call after the first attempt fails", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				model := llm.NewFake(llm.Response{
					Text:  "```emod\n" + processedLibraryDraft + "```\n",
					Usage: llm.Usage{InputTokens: 1000, OutputTokens: 200},
				}).WithError(errors.New("the provider is unavailable")).WithUsage(llm.Usage{InputTokens: 300, OutputTokens: 5})
				service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: model}).connect, nil, nil)

				answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

				require.Equal(t, draftAnswer{Error: "the provider is unavailable", Usage: &usageAnswer{InputTokens: 1300, OutputTokens: 205}}, answer)
			})
		})

		t.Run("deadline", func(t *testing.T) {
			t.Run("answers that the provider did not answer when the model does not answer in ten minutes", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					start := time.Now()

					answer := draftOf(t, service, draftRequestOf(t, libraryDescription, nil, nil))

					require.Equal(t, draftAnswer{Error: "the provider did not answer in 10m0s", Usage: &usageAnswer{}}, answer)
					require.Equal(t, 10*time.Minute, time.Since(start))
				})
			})

			t.Run("stops the call when its context is cancelled before the deadline", func(t *testing.T) {
				configFileInHome(t, localOpenAI)
				synctest.Test(t, func(t *testing.T) {
					service := desktop.NewAIService(environment(map[string]string{}), (&connection{model: llm.NewUnresponsive()}).connect, nil, nil)
					request := draftRequestOf(t, libraryDescription, nil, nil)
					ctx, cancel := context.WithCancel(context.Background())
					answered := make(chan string, 1)
					go func() { answered <- service.GenerateDraft(ctx, request) }()
					synctest.Wait()

					cancel()
					answer := draftAnswerOf(t, <-answered)

					require.Equal(t, draftAnswer{Error: "context canceled", Usage: &usageAnswer{}}, answer)
				})
			})
		})

		t.Run("hides the API key", func(t *testing.T) {
			cases := []struct {
				name  string
				model llm.Model
				shown func(draftAnswer) string
			}{
				{name: "that the model writes in the source of its draft", model: llm.NewFake(llm.Response{Text: "```emod\n" + strings.Replace(libraryDraft, "at the desk\"", "with sk-ant-key-4417\"", 1) + "```\n"}), shown: func(answer draftAnswer) string {
					return answer.Source
				}},
				{name: "in the error of a failed call", model: llm.NewBroken().WithError(errors.New("the gateway refused the key sk-ant-key-4417")), shown: func(answer draftAnswer) string {
					return answer.Error
				}},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
					service := desktop.NewAIService(environment(map[string]string{"ANTHROPIC_API_KEY": "sk-ant-key-4417"}), (&connection{model: tc.model}).connect, nil, nil)

					raw := service.GenerateDraft(context.Background(), draftRequestOf(t, libraryDescription, nil, nil))

					require.Contains(t, tc.shown(draftAnswerOf(t, raw)), "[API key]")
					require.NotContains(t, raw, "4417")
				})
			}
		})
	})

	t.Run("status", func(t *testing.T) {
		t.Run("answers that AI is not configured with no AI setting in the environment or the config file", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			service := serviceWithNoModel(t, environment(map[string]string{}))

			require.Equal(t, statusAnswer{APIKeySources: map[string]string{"anthropic": "", "openai": ""}}, statusOf(t, service))
		})

		t.Run("answers that AI is not configured, with the variable that holds the key of each provider", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			service := serviceWithNoModel(t, environment(map[string]string{"ANTHROPIC_API_KEY": "anthropic-api-key", "OPENAI_API_KEY": "openai-api-key"}))

			require.Equal(t, statusAnswer{APIKeySources: map[string]string{"anthropic": "ANTHROPIC_API_KEY", "openai": "OPENAI_API_KEY"}}, statusOf(t, service))
		})

		t.Run("answers the provider, the model, the host of the endpoint, the tested tier and EMOD_AI_API_KEY as the source of the key of each provider", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_ENDPOINT=https://gateway.example.com:8443/anthropic/v1\n")
			service := serviceWithNoModel(t, environment(map[string]string{
				"EMOD_AI_MODEL":     "claude-opus-5-5",
				"EMOD_AI_API_KEY":   "emod-api-key",
				"ANTHROPIC_API_KEY": "anthropic-api-key",
			}))

			require.Equal(t, statusAnswer{
				Configured:    true,
				Provider:      "anthropic",
				Model:         "claude-opus-5-5",
				Host:          "gateway.example.com:8443",
				TestedTier:    true,
				APIKeySources: map[string]string{"anthropic": "EMOD_AI_API_KEY", "openai": "EMOD_AI_API_KEY"},
			}, statusOf(t, service))
		})

		t.Run("names the key variable of a provider when only that variable gives the key", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=gpt-test\n")
			service := serviceWithNoModel(t, environment(map[string]string{"OPENAI_API_KEY": "openai-api-key"}))

			require.Equal(t, statusAnswer{
				Configured: true,
				Provider:   "openai",
				Model:      "gpt-test",
				Host:       "the OpenAI API",
				Notice: "Notice: emod tests its AI features on Claude through the anthropic provider. With this provider,\n" +
					"emod checks the structure of each answer, but it does not measure the quality of the judgement.",
				APIKeySources: map[string]string{"anthropic": "", "openai": "OPENAI_API_KEY"},
			}, statusOf(t, service))
		})

		t.Run("answers a configuration with no API key as configured, with no source of the key", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
			service := serviceWithNoModel(t, environment(map[string]string{}))

			require.Equal(t, statusAnswer{
				Configured:    true,
				Provider:      "anthropic",
				Model:         "claude-opus-4-8",
				Host:          "the Anthropic API",
				TestedTier:    true,
				APIKeySources: map[string]string{"anthropic": "", "openai": ""},
			}, statusOf(t, service))
		})

		t.Run("key store", func(t *testing.T) {
			t.Run("answers a key in the key store under anthropic/api.anthropic.com and no AI setting as configured, with the source of the key store", func(t *testing.T) {
				configFileInHome(t, "# no AI setting\n")
				osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored-4417"})
				service := serviceWithNoModel(t, environment(map[string]string{}))

				require.Equal(t, statusAnswer{
					Configured:    true,
					Provider:      "anthropic",
					Model:         "claude-opus-4-8",
					Host:          "the Anthropic API",
					TestedTier:    true,
					APIKeySources: map[string]string{"anthropic": "the OS credential store", "openai": ""},
				}, statusOf(t, service))
			})

			t.Run("answers that AI is not configured, with the key store as the source of a provider whose key it holds", func(t *testing.T) {
				configFileInHome(t, "# no AI setting\n")
				osCredentialStore(t, map[string]string{"openai/api.openai.com": "sk-openai-stored"})
				service := serviceWithNoModel(t, environment(map[string]string{}))

				require.Equal(t, statusAnswer{APIKeySources: map[string]string{"anthropic": "", "openai": "the OS credential store"}}, statusOf(t, service))
			})

			t.Run("names the key store only for the keys that it holds for the host of the endpoint in the config file", func(t *testing.T) {
				configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_ENDPOINT=https://gateway.example.com/anthropic\n")
				osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-default", "openai/gateway.example.com": "sk-openai-gateway"})
				service := serviceWithNoModel(t, environment(map[string]string{}))

				require.Equal(t, statusAnswer{
					Configured:    true,
					Provider:      "anthropic",
					Model:         "claude-opus-4-8",
					Host:          "gateway.example.com",
					TestedTier:    true,
					APIKeySources: map[string]string{"anthropic": "", "openai": "the OS credential store"},
				}, statusOf(t, service))
			})

			t.Run("names a variable that gives the key before the key store", func(t *testing.T) {
				configFileInHome(t, "# no AI setting\n")
				osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-default", "openai/api.openai.com": "sk-openai-default"})
				service := serviceWithNoModel(t, environment(map[string]string{"ANTHROPIC_API_KEY": "anthropic-api-key"}))

				require.Equal(t, map[string]string{"anthropic": "ANTHROPIC_API_KEY", "openai": "the OS credential store"}, statusOf(t, service).APIKeySources)
			})

			t.Run("names the credentials file when the OS credential store fails", func(t *testing.T) {
				configPath := configFileInHome(t, "# no AI setting\n")
				keyring.MockInitWithError(errors.New("the secret service is not running"))
				t.Cleanup(keyring.MockInit)
				path := filepath.Join(filepath.Dir(configPath), "credentials.json")
				require.NoError(t, os.WriteFile(path, []byte(`{"anthropic/api.anthropic.com": "sk-ant-in-the-file-4417"}`), 0o600))
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := statusOf(t, service)

				require.True(t, answer.Configured)
				require.Equal(t, map[string]string{"anthropic": path, "openai": ""}, answer.APIKeySources)
			})

			t.Run("holds no part of a key of the key store", func(t *testing.T) {
				configFileInHome(t, "# no AI setting\n")
				osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored-4417", "openai/api.openai.com": "sk-openai-stored-6658"})
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := service.Status()

				require.Contains(t, answer, `"the OS credential store"`)
				for _, part := range []string{"sk-", "4417", "6658"} {
					require.NotContains(t, answer, part)
				}
			})

			t.Run("answers the error envelope for a credentials file that does not parse, with no part of the file", func(t *testing.T) {
				configPath := configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
				path := filepath.Join(filepath.Dir(configPath), "credentials.json")
				require.NoError(t, os.WriteFile(path, []byte(`{"openai/api.openai.com": "sk-openai-4417"`), 0o600))
				service := serviceWithNoModel(t, environment(map[string]string{"EMOD_AI_KEY_STORE": "file", "ANTHROPIC_API_KEY": "anthropic-api-key"}))

				answer := statusOf(t, service)

				require.Contains(t, answer.Error, "credentials file "+path+" could not be parsed")
				require.NotContains(t, answer.Error, "4417")
				require.Equal(t, statusAnswer{Error: answer.Error}, answer)
			})
		})

		t.Run("answers a change to the config file at the next call", func(t *testing.T) {
			path := configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
			service := serviceWithNoModel(t, environment(map[string]string{}))
			require.Equal(t, "anthropic", statusOf(t, service).Provider)

			require.NoError(t, os.WriteFile(path, []byte("EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=llama3.1\n"), 0o600))

			require.Equal(t, "openai", statusOf(t, service).Provider)
		})

		t.Run("holds no part of an API key that the environment sets", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
			service := serviceWithNoModel(t, environment(map[string]string{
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
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := statusOf(t, service)

				require.Contains(t, answer.Error, `EMOD_AI_PROVIDER has an invalid value "bedrock"`)
				require.Equal(t, statusAnswer{Error: answer.Error}, answer)
			})

			t.Run("answers the error envelope with no part of the key for a config file that holds the API key", func(t *testing.T) {
				configFileInHome(t, "EMOD_AI_API_KEY=sk-in-the-file-3381\n")
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := statusOf(t, service)

				require.Contains(t, answer.Error, "holds EMOD_AI_API_KEY")
				require.NotContains(t, answer.Error, "3381")
				require.Equal(t, statusAnswer{Error: answer.Error}, answer)
			})

			t.Run("answers the error envelope without a home directory", func(t *testing.T) {
				t.Setenv("HOME", "")
				service := serviceWithNoModel(t, environment(map[string]string{"EMOD_AI_PROVIDER": "anthropic"}))

				answer := statusOf(t, service)

				require.Contains(t, answer.Error, "home directory")
				require.Equal(t, statusAnswer{Error: answer.Error}, answer)
			})

			t.Run("answers the error envelope for a value of EMOD_AI_KEY_STORE other than file", func(t *testing.T) {
				configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
				service := serviceWithNoModel(t, environment(map[string]string{"EMOD_AI_KEY_STORE": "keychain", "ANTHROPIC_API_KEY": "anthropic-api-key"}))

				require.Equal(t, statusAnswer{Error: `EMOD_AI_KEY_STORE has an invalid value "keychain": the accepted value is file`}, statusOf(t, service))
			})
		})
	})

	t.Run("api key source", func(t *testing.T) {
		t.Run("answers the source of the key and the host for the provider and the endpoint of the request", func(t *testing.T) {
			cases := []struct {
				name   string
				env    map[string]string
				values map[string]string
				answer keySourceAnswer
			}{
				{name: "the anthropic provider with no endpoint, whose key the key store holds", env: map[string]string{}, values: map[string]string{"provider": "anthropic", "endpoint": ""}, answer: keySourceAnswer{Source: "the OS credential store", Host: "the Anthropic API"}},
				{name: "no provider, which is the anthropic provider", env: map[string]string{}, values: map[string]string{}, answer: keySourceAnswer{Source: "the OS credential store", Host: "the Anthropic API"}},
				{name: "an endpoint whose key the key store holds", env: map[string]string{}, values: map[string]string{"provider": "openai", "endpoint": "https://gateway.example.com/v1"}, answer: keySourceAnswer{Source: "the OS credential store", Host: "gateway.example.com"}},
				{name: "an endpoint at another host, whose key no source gives", env: map[string]string{}, values: map[string]string{"provider": "openai", "endpoint": "http://localhost:11434/v1"}, answer: keySourceAnswer{Host: "localhost:11434"}},
				{name: "a key that a variable gives", env: map[string]string{"OPENAI_API_KEY": "sk-openai-from-the-variable"}, values: map[string]string{"provider": "openai", "endpoint": "http://localhost:11434/v1"}, answer: keySourceAnswer{Source: "OPENAI_API_KEY", Variable: "OPENAI_API_KEY", Host: "localhost:11434"}},
				{name: "the provider and the endpoint that variables give, whatever the request holds", env: map[string]string{"EMOD_AI_PROVIDER": "openai", "EMOD_AI_ENDPOINT": "https://gateway.example.com/v1"}, values: map[string]string{"provider": "anthropic", "endpoint": "http://localhost:11434/v1"}, answer: keySourceAnswer{Source: "the OS credential store", Host: "gateway.example.com"}},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					configFileInHome(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_ENDPOINT=https://gateway.example.com/v1\nEMOD_AI_MODEL=llama3.1\n")
					osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored-4417", "openai/gateway.example.com": "sk-openai-gateway-6658"})
					service := serviceWithNoModel(t, environment(tc.env))

					answer := service.APIKeySource(requestOf(t, tc.values))

					require.Equal(t, tc.answer, keySourceAnswerOf(t, answer))
					for _, part := range []string{"sk-", "4417", "6658"} {
						require.NotContains(t, answer, part)
					}
				})
			}
		})

		t.Run("names the credentials file when the OS credential store fails", func(t *testing.T) {
			configPath := configFileInHome(t, "")
			keyring.MockInitWithError(errors.New("the secret service is not running"))
			t.Cleanup(keyring.MockInit)
			path := credentialsFileInHome(t, configPath, `{"anthropic/api.anthropic.com": "sk-ant-in-the-file-4417"}`)
			service := serviceWithNoModel(t, environment(map[string]string{}))

			answer := service.APIKeySource(requestOf(t, map[string]string{"provider": "anthropic"}))

			require.Equal(t, keySourceAnswer{Source: path, Host: "the Anthropic API"}, keySourceAnswerOf(t, answer))
			require.NotContains(t, answer, "4417")
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name    string
				env     map[string]string
				request string
				setup   func(t *testing.T, configPath string)
				refusal func(configPath string) string
			}{
				{name: "a request that is not valid JSON", env: map[string]string{}, request: `{"provider": {"value": "openai"`, refusal: func(string) string { return "reading the settings to find the API key" }},
				{name: "a request with a key that the service does not read", env: map[string]string{}, request: `{"provider": {"value": "openai"}, "apiKey": {"value": "sk-typed-4417"}}`, refusal: func(string) string { return "reading the settings to find the API key" }},
				{name: "a value of EMOD_AI_KEY_STORE other than file", env: map[string]string{"EMOD_AI_KEY_STORE": "keychain"}, request: `{}`, refusal: func(string) string { return `EMOD_AI_KEY_STORE has an invalid value "keychain"` }},
				{name: "a credentials file that does not parse", env: map[string]string{}, request: `{}`, setup: func(t *testing.T, configPath string) {
					credentialsFileInHome(t, configPath, `{"anthropic/api.anthropic.com": "sk-ant-4417"`)
				}, refusal: func(configPath string) string {
					return "credentials file " + filepath.Join(filepath.Dir(configPath), "credentials.json") + " could not be parsed"
				}},
			}

			for _, tc := range cases {
				t.Run("answers the error envelope for "+tc.name+", without a key", func(t *testing.T) {
					configPath := configFileInHome(t, "")
					osCredentialStore(t, map[string]string{})
					if tc.setup != nil {
						tc.setup(t, configPath)
					}
					service := serviceWithNoModel(t, environment(tc.env))

					answer := service.APIKeySource(tc.request)

					require.Contains(t, keySourceAnswerOf(t, answer).Error, tc.refusal(configPath))
					require.Equal(t, keySourceAnswer{Error: keySourceAnswerOf(t, answer).Error}, keySourceAnswerOf(t, answer))
					require.NotContains(t, answer, "4417")
				})
			}

			t.Run("answers the error envelope without a home directory", func(t *testing.T) {
				t.Setenv("HOME", "")
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := keySourceAnswerOf(t, service.APIKeySource(`{}`))

				require.Contains(t, answer.Error, "home directory")
				require.Equal(t, keySourceAnswer{Error: answer.Error}, answer)
			})
		})
	})

	t.Run("clear", func(t *testing.T) {
		t.Run("removes the key of the provider and the host of the request from both stores, keeps the key of each other host, and answers that no source gives a key", func(t *testing.T) {
			configPath := configFileInHome(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_ENDPOINT=https://gateway.example.com/v1\nEMOD_AI_MODEL=llama3.1\n")
			osCredentialStore(t, map[string]string{"openai/localhost:11434": "sk-openai-local-4417", "openai/gateway.example.com": "sk-openai-gateway", "anthropic/localhost:11434": "sk-ant-local"})
			path := credentialsFileInHome(t, configPath, `{"openai/localhost:11434": "sk-openai-local-in-the-file", "openai/api.openai.com": "sk-openai-default"}`)
			service := serviceWithNoModel(t, environment(map[string]string{}))

			answer := service.ClearAPIKey(requestOf(t, map[string]string{"provider": "openai", "endpoint": "http://localhost:11434/v1"}))

			require.Equal(t, keySourceAnswer{Host: "localhost:11434"}, keySourceAnswerOf(t, answer))
			require.NotContains(t, answer, "4417")
			require.Equal(t, map[string]string{"openai/localhost:11434": "", "openai/gateway.example.com": "sk-openai-gateway", "anthropic/localhost:11434": "sk-ant-local"}, osKeysOf(t, "openai/localhost:11434", "openai/gateway.example.com", "anthropic/localhost:11434"))
			require.Equal(t, map[string]string{"openai/api.openai.com": "sk-openai-default"}, credentialsIn(t, path))
			require.Equal(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_ENDPOINT=https://gateway.example.com/v1\nEMOD_AI_MODEL=llama3.1\n", contentOf(t, configPath))
		})

		t.Run("removes the key of the provider and the endpoint that variables give, whatever the request holds", func(t *testing.T) {
			configFileInHome(t, "")
			osCredentialStore(t, map[string]string{"openai/gateway.example.com": "sk-openai-gateway", "anthropic/localhost:11434": "sk-ant-local"})
			service := serviceWithNoModel(t, environment(map[string]string{"EMOD_AI_PROVIDER": "openai", "EMOD_AI_ENDPOINT": "https://gateway.example.com/v1"}))

			answer := keySourceAnswerOf(t, service.ClearAPIKey(requestOf(t, map[string]string{"provider": "anthropic", "endpoint": "http://localhost:11434/v1"})))

			require.Equal(t, keySourceAnswer{Host: "gateway.example.com"}, answer)
			require.Equal(t, map[string]string{"openai/gateway.example.com": "", "anthropic/localhost:11434": "sk-ant-local"}, osKeysOf(t, "openai/gateway.example.com", "anthropic/localhost:11434"))
		})

		t.Run("a save and a clear that start while the other runs wait until it ends, so each keeps the change of the other", func(t *testing.T) {
			saveRequest := requestOf(t, map[string]string{"provider": "openai", "endpoint": "https://b.example/v1", "model": "llama3.1", "api_key": "sk-openai-b"})
			clearRequest := requestOf(t, map[string]string{"provider": "openai", "endpoint": "https://a.example/v1"})
			save := func(service *desktop.AIService) string { return service.SaveSettings(saveRequest) }
			clear := func(service *desktop.AIService) string { return service.ClearAPIKey(clearRequest) }
			cases := []struct {
				name           string
				first          func(*desktop.AIService) string
				second         func(*desktop.AIService) string
				whileFirstRuns map[string]string
			}{
				{name: "a clear while a save runs", first: save, second: clear, whileFirstRuns: map[string]string{"openai/a.example": "sk-openai-a", "openai/b.example": "sk-openai-b"}},
				{name: "a save while a clear runs", first: clear, second: save, whileFirstRuns: map[string]string{}},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					configPath := configFileInHome(t, "")
					path := credentialsFileInHome(t, configPath, `{"openai/a.example": "sk-openai-a"}`)
					synctest.Test(t, func(t *testing.T) {
						menu := &waitingMenu{}
						service := serviceShowing(t, environment(map[string]string{"EMOD_AI_KEY_STORE": "file"}), menu)
						menu.release = make(chan struct{})
						answers := make(chan string, 2)

						go func() { answers <- tc.first(service) }()
						synctest.Wait()
						go func() { answers <- tc.second(service) }()
						synctest.Wait()
						whileFirstRuns := credentialsIn(t, path)
						close(menu.release)

						require.NotContains(t, <-answers+<-answers, `"error"`)
						require.Equal(t, tc.whileFirstRuns, whileFirstRuns)
						require.Equal(t, map[string]string{"openai/b.example": "sk-openai-b"}, credentialsIn(t, path))
					})
				})
			}
		})

		t.Run("answers the variable that gives the key after the removal", func(t *testing.T) {
			configFileInHome(t, "")
			osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"})
			service := serviceWithNoModel(t, environment(map[string]string{"ANTHROPIC_API_KEY": "sk-ant-from-the-variable"}))

			answer := keySourceAnswerOf(t, service.ClearAPIKey(requestOf(t, map[string]string{"provider": "anthropic"})))

			require.Equal(t, keySourceAnswer{Source: "ANTHROPIC_API_KEY", Variable: "ANTHROPIC_API_KEY", Host: "the Anthropic API"}, answer)
			require.Equal(t, map[string]string{"anthropic/api.anthropic.com": ""}, osKeysOf(t, "anthropic/api.anthropic.com"))
		})

		t.Run("answers no error for a host whose key the key store does not hold", func(t *testing.T) {
			configFileInHome(t, "")
			osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"})
			service := serviceWithNoModel(t, environment(map[string]string{}))

			answer := keySourceAnswerOf(t, service.ClearAPIKey(requestOf(t, map[string]string{"provider": "anthropic", "endpoint": "https://gateway.example.com/anthropic"})))

			require.Equal(t, keySourceAnswer{Host: "gateway.example.com"}, answer)
			require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"}, osKeysOf(t, "anthropic/api.anthropic.com"))
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name    string
				env     map[string]string
				request string
				refusal string
			}{
				{name: "a request that is not valid JSON", env: map[string]string{}, request: `{"provider": {"value": "anthropic"`, refusal: "reading the settings to clear the API key"},
				{name: "a request with a key that the service does not read", env: map[string]string{}, request: `{"provider": {"value": "anthropic"}, "apiKey": {"value": "sk-typed-4417"}}`, refusal: "reading the settings to clear the API key"},
				{name: "a value of EMOD_AI_KEY_STORE other than file", env: map[string]string{"EMOD_AI_KEY_STORE": "keychain"}, request: `{"provider": {"value": "anthropic"}}`, refusal: `EMOD_AI_KEY_STORE has an invalid value "keychain"`},
			}

			for _, tc := range cases {
				t.Run("answers the error envelope for "+tc.name+", and the key store keeps the key", func(t *testing.T) {
					configFileInHome(t, "")
					osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"})
					service := serviceWithNoModel(t, environment(tc.env))

					answer := service.ClearAPIKey(tc.request)

					require.Contains(t, keySourceAnswerOf(t, answer).Error, tc.refusal)
					require.Equal(t, keySourceAnswer{Error: keySourceAnswerOf(t, answer).Error}, keySourceAnswerOf(t, answer))
					require.NotContains(t, answer, "4417")
					require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"}, osKeysOf(t, "anthropic/api.anthropic.com"))
				})
			}

			t.Run("answers the error envelope for a credentials file that does not parse, without a key, and both stores keep the key", func(t *testing.T) {
				configPath := configFileInHome(t, "")
				osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"})
				original := `{"anthropic/api.anthropic.com": "sk-ant-4417"`
				path := credentialsFileInHome(t, configPath, original)
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := service.ClearAPIKey(requestOf(t, map[string]string{"provider": "anthropic"}))

				require.Contains(t, keySourceAnswerOf(t, answer).Error, "credentials file "+path+" could not be parsed")
				require.NotContains(t, answer, "4417")
				require.Equal(t, original, contentOf(t, path))
				require.Equal(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"}, osKeysOf(t, "anthropic/api.anthropic.com"))
			})

			t.Run("answers the error envelope without a home directory", func(t *testing.T) {
				t.Setenv("HOME", "")
				service := serviceWithNoModel(t, environment(map[string]string{}))

				answer := keySourceAnswerOf(t, service.ClearAPIKey(requestOf(t, map[string]string{"provider": "anthropic"})))

				require.Contains(t, answer.Error, "home directory")
				require.Equal(t, keySourceAnswer{Error: answer.Error}, answer)
			})
		})
	})

	t.Run("undo", func(t *testing.T) {
		t.Run("tells the menu each answer of the page in the order that it gets them", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			menu := &shownMenu{}
			service := serviceShowing(t, environment(map[string]string{}), menu)

			service.SetUndoAvailable(true)
			service.SetUndoAvailable(false)
			service.SetUndoAvailable(true)

			require.Equal(t, []bool{true, false, true}, menu.undoAvailable)
		})

		t.Run("a service with no menu tells nothing and does not panic", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			service := serviceWithNoModel(t, environment(map[string]string{}))

			require.NotPanics(t, func() { service.SetUndoAvailable(true) })
		})
	})

	t.Run("menu", func(t *testing.T) {
		t.Run("a new service shows that AI is not configured with no AI setting in the environment or the config file", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			menu := &shownMenu{}

			serviceShowing(t, environment(map[string]string{}), menu)

			require.Equal(t, shownMenu{shown: true, configured: false}, *menu)
		})

		t.Run("a new service shows that AI is configured with the settings of the config file", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_ENDPOINT=http://localhost:11434/v1\nEMOD_AI_MODEL=llama3.1\n")
			menu := &shownMenu{}

			serviceShowing(t, environment(map[string]string{}), menu)

			require.Equal(t, shownMenu{shown: true, configured: true}, *menu)
		})

		t.Run("refusals", func(t *testing.T) {
			cases := []struct {
				name   string
				config string
			}{
				{name: "a config file whose settings the configuration refuses", config: "EMOD_AI_PROVIDER=bedrock\n"},
				{name: "a config file that holds the API key", config: "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_API_KEY=sk-in-the-file-3381\n"},
			}

			for _, tc := range cases {
				t.Run("a new service shows that AI is not configured for "+tc.name, func(t *testing.T) {
					configFileInHome(t, tc.config)
					menu := &shownMenu{}

					serviceShowing(t, environment(map[string]string{}), menu)

					require.Equal(t, shownMenu{shown: true, configured: false}, *menu)
				})
			}

			t.Run("a new service shows that AI is not configured for a value of EMOD_AI_KEY_STORE that the configuration refuses", func(t *testing.T) {
				configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
				menu := &shownMenu{}

				serviceShowing(t, environment(map[string]string{"EMOD_AI_KEY_STORE": "keychain"}), menu)

				require.Equal(t, shownMenu{shown: true, configured: false}, *menu)
			})

			t.Run("a new service shows that AI is not configured for a credentials file that does not parse", func(t *testing.T) {
				configPath := configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\n")
				path := filepath.Join(filepath.Dir(configPath), "credentials.json")
				require.NoError(t, os.WriteFile(path, []byte(`{"openai/api.openai.com": "sk-openai-4417"`), 0o600))
				menu := &shownMenu{}

				serviceShowing(t, environment(map[string]string{"EMOD_AI_KEY_STORE": "file", "ANTHROPIC_API_KEY": "anthropic-api-key"}), menu)

				require.Equal(t, shownMenu{shown: true, configured: false}, *menu)
			})

			t.Run("a new service shows that AI is not configured without a home directory", func(t *testing.T) {
				t.Setenv("HOME", "")
				menu := &shownMenu{}

				serviceShowing(t, environment(map[string]string{"EMOD_AI_PROVIDER": "anthropic"}), menu)

				require.Equal(t, shownMenu{shown: true, configured: false}, *menu)
			})
		})

		t.Run("an accepted save that configures AI shows that AI is configured", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			menu := &shownMenu{}
			service := serviceShowing(t, environment(map[string]string{}), menu)

			answer := saveOf(t, service, map[string]string{"provider": "openai", "endpoint": "http://localhost:11434/v1", "model": "llama3.1"})

			require.Empty(t, answer.Error)
			require.Equal(t, shownMenu{shown: true, configured: true}, *menu)
		})

		t.Run("an accepted save of only a typed key shows that AI is configured", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			osCredentialStore(t, map[string]string{})
			menu := &shownMenu{}
			service := serviceShowing(t, environment(map[string]string{}), menu)

			answer := saveOf(t, service, map[string]string{"api_key": "sk-ant-typed-4417"})

			require.Empty(t, answer.Error)
			require.Equal(t, shownMenu{shown: true, configured: true}, *menu)
		})

		t.Run("an accepted clear of the only key shows that AI is not configured", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"})
			menu := &shownMenu{}
			service := serviceShowing(t, environment(map[string]string{}), menu)
			require.Equal(t, shownMenu{shown: true, configured: true}, *menu)

			answer := keySourceAnswerOf(t, service.ClearAPIKey(requestOf(t, map[string]string{"provider": "anthropic"})))

			require.Empty(t, answer.Error)
			require.Equal(t, shownMenu{shown: true, configured: false}, *menu)
		})

		t.Run("a refused clear shows the menu nothing", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			osCredentialStore(t, map[string]string{"anthropic/api.anthropic.com": "sk-ant-stored"})
			menu := &shownMenu{}
			service := serviceShowing(t, environment(map[string]string{}), menu)
			*menu = shownMenu{}

			answer := keySourceAnswerOf(t, service.ClearAPIKey(`{"provider": {"value": "anthropic"`))

			require.NotEmpty(t, answer.Error)
			require.Equal(t, shownMenu{}, *menu)
		})

		t.Run("a refused save shows the menu nothing", func(t *testing.T) {
			configFileInHome(t, "# no AI setting\n")
			menu := &shownMenu{}
			service := serviceShowing(t, environment(map[string]string{}), menu)
			*menu = shownMenu{}

			answer := saveOf(t, service, map[string]string{"provider": "bedrock", "model": "new-model"})

			require.Contains(t, answer.Error, `EMOD_AI_PROVIDER has an invalid value "bedrock"`)
			require.Equal(t, shownMenu{}, *menu)
		})
	})

	t.Run("errors", func(t *testing.T) {
		t.Run("answers the error envelope for a config file that holds the API key", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_API_KEY=sk-in-the-file-3381\n")
			service := serviceWithNoModel(t, environment(map[string]string{}))

			answer := settingsOf(t, service)

			require.Contains(t, answer.Error, "holds EMOD_AI_API_KEY")
			require.NotContains(t, answer.Error, "3381")
			require.Equal(t, settingsAnswer{Error: answer.Error}, answer)
		})

		t.Run("answers the error envelope with no part of an API key on a line it cannot parse", func(t *testing.T) {
			configFileInHome(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_API_KEY sk-ant-api03-5129\n")
			service := serviceWithNoModel(t, environment(map[string]string{}))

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
			service := serviceWithNoModel(t, environment(map[string]string{}))

			answer := settingsOf(t, service)

			require.Contains(t, answer.Error, path)
		})

		t.Run("answers the error envelope without a home directory", func(t *testing.T) {
			t.Setenv("HOME", "")
			service := serviceWithNoModel(t, environment(map[string]string{"EMOD_AI_MODEL": "env-model"}))

			answer := settingsOf(t, service)

			require.Contains(t, answer.Error, "home directory")
			require.Equal(t, settingsAnswer{Error: answer.Error}, answer)
		})
	})
}

// The only implementation of AIMenu is in cmd/emod-desktop, which no test target
// builds. An InvokeAsync before the app runs panics at launch, so this reads the
// source of the shell instead.
func TestAIMenuImplementation(t *testing.T) {
	t.Run("the shell's AI menu changes its items in place before the app runs, and on the main thread after", func(t *testing.T) {
		body := methodBody(t, "../../cmd/emod-desktop/ai_menu.go", "aiMenu", "Show")

		handedOff := regexp.MustCompile(`(?s)application\.InvokeAsync\(func\(\) \{(.*?)\}\)`).FindStringSubmatch(body)
		require.Len(t, handedOff, 2, "Show must hand a closure to application.InvokeAsync")
		require.Contains(t, handedOff[1], "apply(",
			"the change must be applied inside the closure handed to the main thread")

		beforeRun := regexp.MustCompile(`(?s)if !m\.running\.Load\(\) \{(.*?)\n\t\}`).FindStringSubmatch(body)
		require.Len(t, beforeRun, 2, "Show must apply the change in place only while the app is not yet running")
		require.Contains(t, beforeRun[1], "apply(")
		require.NotContains(t, beforeRun[1], "InvokeAsync",
			"before the app runs there is no main thread to hand to")
		require.Contains(t, beforeRun[1], "return",
			"a change before the app runs must not reach InvokeAsync, which panics before app.Run")
	})

	t.Run("the shell's AI menu hides its items while AI is not configured", func(t *testing.T) {
		apply := methodBody(t, "../../cmd/emod-desktop/ai_menu.go", "aiMenu", "apply")

		require.Contains(t, apply, "SetHidden(!configured)",
			"an item that needs AI configured must hide while AI is not configured, and show while it is")
	})

	t.Run("the shell's AI menu builds Show AI Panel, Review Model and Undo AI Change in that order as the items that hide while AI is not configured, with Review Model asking the page for a review and Undo AI Change off", func(t *testing.T) {
		source, err := os.ReadFile("../../cmd/emod-desktop/ai_menu.go")
		require.NoError(t, err)
		build := regexp.MustCompile(`(?s)func newAIMenu\([^)]*\) \*aiMenu \{(.*?)\n\}`).FindStringSubmatch(string(source))
		require.Len(t, build, 2, "ai_menu.go must build the AI menu in newAIMenu")

		reviewModel := regexp.MustCompile(`(\w+) := application\.NewMenuItem\("Review Model"\)\.\s*OnClick\(func\(\*application\.Context\) \{\s*window\.EmitEvent\("ai:review-requested"\)`).FindStringSubmatch(build[1])
		require.Len(t, reviewModel, 2, "a click on Review Model must ask the page for a review with ai:review-requested")
		undo := regexp.MustCompile(`(\w+) := application\.NewMenuItem\("Undo AI Change"\)\.\s*SetEnabled\(false\)`).FindStringSubmatch(build[1])
		require.Len(t, undo, 2, "Undo AI Change must start off: the page turns it on when Undo can go back")
		items := regexp.MustCompile(`items: \[\]\*application\.MenuItem\{([^}]*)\}`).FindStringSubmatch(build[1])
		require.Len(t, items, 2, "newAIMenu must list the items that hide while AI is not configured")
		require.Equal(t, []string{"showPanel", reviewModel[1], undo[1]}, strings.Split(strings.ReplaceAll(items[1], " ", ""), ","),
			"Review Model must follow Show AI Panel and come before Undo AI Change, and all three must hide while AI is not configured")
		turnedOnAndOff := regexp.MustCompile(`undo:\s*(\w+)`).FindStringSubmatch(build[1])
		require.Equal(t, []string{"undo: " + undo[1], undo[1]}, turnedOnAndOff,
			"the item that SetUndoAvailable turns on and off must be Undo AI Change")
	})

	t.Run("the shell's AI menu turns Undo AI Change on or off in place before the app runs, and on the main thread after, and rebuilds no menu", func(t *testing.T) {
		body := methodBody(t, "../../cmd/emod-desktop/ai_menu.go", "aiMenu", "SetUndoAvailable")

		handedOff := regexp.MustCompile(`(?s)application\.InvokeAsync\(func\(\) \{(.*?)\}\)`).FindStringSubmatch(body)
		require.Len(t, handedOff, 2, "SetUndoAvailable must hand a closure to application.InvokeAsync")
		require.Contains(t, handedOff[1], "m.undo.SetEnabled(available)",
			"the item must change inside the closure handed to the main thread")

		beforeRun := regexp.MustCompile(`(?s)if !m\.running\.Load\(\) \{(.*?)\n\t\}`).FindStringSubmatch(body)
		require.Len(t, beforeRun, 2, "SetUndoAvailable must change the item in place only while the app is not yet running")
		require.Contains(t, beforeRun[1], "m.undo.SetEnabled(available)")
		require.NotContains(t, beforeRun[1], "InvokeAsync",
			"before the app runs there is no main thread to hand to")
		require.Contains(t, beforeRun[1], "return",
			"a change before the app runs must not reach InvokeAsync, which panics before app.Run")

		require.NotRegexp(t, `Update\(|NewMenu|SetApplicationMenu`, body,
			"a rebuild of the menu discards the items that macOS adds at launch")
	})

	t.Run("the shell starts the AI menu when the app has started", func(t *testing.T) {
		source, err := os.ReadFile("../../cmd/emod-desktop/main.go")
		require.NoError(t, err)

		onStarted := regexp.MustCompile(`(?s)OnApplicationEvent\(events\.Common\.ApplicationStarted, func\([^)]*\) \{(.*?)\n\t\}\)`).FindStringSubmatch(string(source))
		require.Len(t, onStarted, 2, "main.go must act on ApplicationStarted")
		require.Contains(t, onStarted[1], "aiMenu.started()",
			"an AI menu that is never started applies every change off the main thread")

		started := methodBody(t, "../../cmd/emod-desktop/ai_menu.go", "aiMenu", "started")
		require.Contains(t, started, "running.Store(true)",
			"an AI menu that does not record that the app runs applies every change off the main thread")
	})
}

func TestAIProgressListenerImplementation(t *testing.T) {
	t.Run("the shell gives the AI service the listener that emits each report to the page as ai:progress", func(t *testing.T) {
		source, err := os.ReadFile("../../cmd/emod-desktop/main.go")
		require.NoError(t, err)

		service := regexp.MustCompile(`desktop\.NewAIService\(([^\n]*)\)\n`).FindStringSubmatch(string(source))
		require.Len(t, service, 2, "main.go must build the AI service with desktop.NewAIService")
		require.Contains(t, service[1], "&aiProgressEvents{window: window}",
			"an AI service with no listener shows the page no attempt of a call")

		attemptEnded := methodBody(t, "../../cmd/emod-desktop/ai_progress_events.go", "aiProgressEvents", "AttemptEnded")
		require.Contains(t, attemptEnded, `EmitEvent("ai:progress", report)`,
			"the page decodes the report of an attempt as the service wrote it")
	})
}

var (
	paymentSource  = test.BillingPayments
	currencySource = strings.Replace(test.BillingPayments, "          amount = required(int)\n        }\n      }\n\n      flow",
		"          amount = required(int)\n          currency = required(string)\n        }\n      }\n\n      flow", 1)
)

const paymentWithASpecAndAnInvariant = `emod = 1

model "Billing" {
}

context "Payments" {
  aggregate "Payment" {
    invariants {
      PositiveAmount = "A payment takes a positive amount"
    }

    slice "Take Payment" {
      command "TakePayment" {
        fields {
          amount = required(int)
        }
      }

      event "PaymentTaken" {
        fields {
          amount = required(int)
        }
      }

      flow = <<-FLOW
        command -> event: TakePayment -> PaymentTaken
      FLOW

      spec "takes a payment" {
        when = TakePayment
        then = [PaymentTaken]
      }
    }
  }
}
`

func editRequestOf(t *testing.T, instruction, source, filename string) string {
	t.Helper()

	b, err := json.Marshal(map[string]string{"instruction": instruction, "source": source, "filename": filename})
	require.NoError(t, err)

	return string(b)
}

const refundsContext = `
context "Refunds" {
  aggregate "Refund" {
    slice "Issue Refund" {
      command "IssueRefund" {
        fields {
          amount = required(int)
        }
      }

      event "RefundIssued" {
        fields {
          amount = required(int)
        }
      }

      flow = <<-FLOW
        command -> event:    IssueRefund -> RefundIssued
      FLOW
    }
  }
}
`

func askRequestOf(t *testing.T, question, source, filename string) string {
	t.Helper()

	b, err := json.Marshal(map[string]string{"question": question, "source": source, "filename": filename})
	require.NoError(t, err)

	return string(b)
}

func askOf(t *testing.T, service *desktop.AIService, request string) askAnswer {
	t.Helper()

	return askAnswerOf(t, service.Ask(context.Background(), request))
}

func askAnswerOf(t *testing.T, raw string) askAnswer {
	t.Helper()

	var answer askAnswer
	require.NoError(t, json.Unmarshal([]byte(raw), &answer))

	return answer
}

func reviewRequestOf(t *testing.T, source, filename string) string {
	t.Helper()

	b, err := json.Marshal(map[string]string{"source": source, "filename": filename})
	require.NoError(t, err)

	return string(b)
}

func keysOfALintDiagnosticOfTheViewersParse(t *testing.T) []string {
	t.Helper()

	warnedSource := strings.ReplaceAll(paymentSource, "PaymentTaken", "PaymentUpdated")
	var parsed struct {
		Diagnostics []map[string]json.RawMessage `json:"diagnostics"`
	}
	require.NoError(t, json.Unmarshal([]byte((&desktop.ModelService{}).ParseEmod(sourceEnvelope(t, warnedSource))), &parsed))
	require.NotEmpty(t, parsed.Diagnostics)
	require.Contains(t, parsed.Diagnostics[0], "rule_name", "the diagnostic must come from a lint rule, as each finding does")

	return mapKeys(parsed.Diagnostics[0])
}

func reviewOf(t *testing.T, service *desktop.AIService, request string) reviewAnswer {
	t.Helper()

	return reviewAnswerOf(t, service.Review(context.Background(), request))
}

func reviewAnswerOf(t *testing.T, raw string) reviewAnswer {
	t.Helper()

	var answer reviewAnswer
	require.NoError(t, json.Unmarshal([]byte(raw), &answer))

	return answer
}

func moveRequestOf(t *testing.T, source, filename string, findings []findingAnswer) string {
	t.Helper()

	b, err := json.Marshal(map[string]any{"source": source, "filename": filename, "findings": findings})
	require.NoError(t, err)

	return string(b)
}

func movedOf(t *testing.T, service *desktop.AIService, request string) moveAnswer {
	t.Helper()

	var answer moveAnswer
	require.NoError(t, json.Unmarshal([]byte(service.MoveFindings(request)), &answer))

	return answer
}

const emailDescription = "Customers email us. We classify each email, and each complaint becomes a support case for an agent."

func questionsRequestOf(t *testing.T, description string) string {
	t.Helper()

	b, err := json.Marshal(map[string]string{"description": description})
	require.NoError(t, err)

	return string(b)
}

func questionnaireOf(t *testing.T, service *desktop.AIService, request string) questionnaireAnswer {
	t.Helper()

	return questionnaireAnswerOf(t, service.GenerateQuestions(context.Background(), request))
}

func questionnaireAnswerOf(t *testing.T, raw string) questionnaireAnswer {
	t.Helper()

	var answer questionnaireAnswer
	require.NoError(t, json.Unmarshal([]byte(raw), &answer))

	return answer
}

const libraryDescription = "A member borrows copies of books at the desk of the library, and a librarian reads which copies each member holds."

const libraryDraft = `emod = 1

# Assumption 1: A member borrows each copy at the desk.
# Assumption 2: Nobody reserves a copy before a member borrows it.
model "Library" {
}

context "Lending" {
  aggregate "Copy" {
    # Rule: a member holds at most five copies at one time.
    slice "Borrow Copy" {
      description = "A member borrows a copy at the desk"

      command "BorrowCopy" {
        fields {
          copyId   = required(string)
          memberId = required(string)
        }
      }

      event "CopyBorrowed" {
        fields {
          copyId     = required(string)
          memberId   = required(string)
          borrowedAt = required(datetime)
        }
      }

      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }

    # Rule: a copy stays on the list until the member returns it.
    slice "Borrowed Copies" {
      description = "A librarian reads the copies that each member holds"

      view "BorrowedCopiesView" {
        subscribes = [CopyBorrowed]

        fields {
          copyId   = required(string)
          memberId = required(string)
        }
      }
    }
  }
}
`

const unarrangedLibraryDraft = `emod = 1

# Assumption 1: A member borrows each copy at the desk.
# Assumption 2: Nobody reserves a copy before a member borrows it.
model "Library" {
}

context "Lending" {
  aggregate "Copy" {
    # Rule: a copy stays on the list until the member returns it.
    slice "Borrowed Copies" {
      description = "A librarian reads the copies that each member holds"
      view "BorrowedCopiesView" {
        subscribes = [CopyBorrowed]
        fields {
          copyId = required(string)
          memberId = required(string)
        }
      }
    }

    # Rule: a member holds at most five copies at one time.
    slice "Borrow Copy" {
      description = "A member borrows a copy at the desk"
      command "BorrowCopy" {
        fields {
          copyId = required(string)
          memberId = required(string)
        }
      }
      event "CopyBorrowed" {
        fields {
          copyId = required(string)
          memberId = required(string)
          borrowedAt = required(datetime)
        }
      }
      flow = <<-FLOW
        command -> event:    BorrowCopy -> CopyBorrowed
      FLOW
    }
  }
}
`

var (
	processedLibraryDraft = strings.ReplaceAll(libraryDraft, "BorrowCopy", "CopyProcessed")
	lentLibraryDraft      = strings.Replace(processedLibraryDraft, "        command -> event:    CopyProcessed -> CopyBorrowed\n",
		"        command -> event:    CopyProcessed -> CopyBorrowed\n        command -> event:    CopyProcessed -> CopyLent\n", 1)
)

func libraryQuestions() []askedQuestion {
	return []askedQuestion{
		{Number: 1, Topic: "actors", Text: "Who records a loan at the desk?", Choices: []offeredChoice{
			{Letter: "A", Text: "A librarian scans the copy"},
			{Letter: "B", Text: "The member scans the copy at a kiosk"},
		}},
		{Number: 2, Topic: "consistency", Text: "How many copies can a member hold at one time?", Choices: []offeredChoice{
			{Letter: "A", Text: "Up to three copies"},
			{Letter: "B", Text: "Any number of copies"},
		}},
		{Number: 3, Topic: "failures", Text: "What happens when a member returns a copy late?", Choices: []offeredChoice{
			{Letter: "A", Text: "The library charges a fine"},
			{Letter: "B", Text: "Nothing happens"},
		}},
	}
}

func draftRequestOf(t *testing.T, description string, questions []askedQuestion, answers []answerGiven) string {
	t.Helper()

	b, err := json.Marshal(map[string]any{"description": description, "questions": questions, "answers": answers})
	require.NoError(t, err)

	return string(b)
}

type svgLabel struct {
	text string
	x    float64
}

func svgLabelsOf(t *testing.T, svg string) []svgLabel {
	t.Helper()

	decoder := xml.NewDecoder(strings.NewReader(svg))
	var labels []svgLabel
	var open *svgLabel
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		switch element := token.(type) {
		case xml.StartElement:
			if element.Name.Local != "text" {
				continue
			}
			open = &svgLabel{}
			for _, attribute := range element.Attr {
				if attribute.Name.Local == "x" {
					open.x, err = strconv.ParseFloat(attribute.Value, 64)
					require.NoError(t, err)
				}
			}
		case xml.CharData:
			if open != nil {
				open.text += string(element)
			}
		case xml.EndElement:
			if element.Name.Local == "text" && open != nil {
				labels = append(labels, *open)
				open = nil
			}
		}
	}
	require.NotEmpty(t, labels, "the svg holds no text")

	return labels
}

func labelTextsOf(labels []svgLabel) []string {
	texts := make([]string, 0, len(labels))
	for _, label := range labels {
		texts = append(texts, label.text)
	}

	return texts
}

func labelled(t *testing.T, labels []svgLabel, text string) svgLabel {
	t.Helper()

	var found []svgLabel
	for _, label := range labels {
		if label.text == text {
			found = append(found, label)
		}
	}
	require.Len(t, found, 1, "the svg must draw %s once", text)

	return found[0]
}

func draftRequestOfCall(t *testing.T, callNumber int, description string) string {
	t.Helper()

	b, err := json.Marshal(map[string]any{"call_number": callNumber, "description": description})
	require.NoError(t, err)

	return string(b)
}

func draftOf(t *testing.T, service *desktop.AIService, request string) draftAnswer {
	t.Helper()

	return draftAnswerOf(t, service.GenerateDraft(context.Background(), request))
}

func draftAnswerOf(t *testing.T, raw string) draftAnswer {
	t.Helper()

	var answer draftAnswer
	require.NoError(t, json.Unmarshal([]byte(raw), &answer))

	return answer
}

func editRequestOfCall(t *testing.T, callNumber int, instruction, source, filename string) string {
	t.Helper()

	b, err := json.Marshal(map[string]any{"call_number": callNumber, "instruction": instruction, "source": source, "filename": filename})
	require.NoError(t, err)

	return string(b)
}

func editRequestWithFocusOf(t *testing.T, instruction, source, filename string, focus map[string]string) string {
	t.Helper()

	b, err := json.Marshal(map[string]any{"instruction": instruction, "source": source, "filename": filename, "focus": focus})
	require.NoError(t, err)

	return string(b)
}

func editConversionOf(t *testing.T, source string, focus map[string]string, convert any) string {
	t.Helper()

	request := map[string]any{"instruction": "Convert the context Payments to mode dcb.", "source": source, "filename": "billing.emod", "convert_to_dcb": convert}
	if focus != nil {
		request["focus"] = focus
	}
	b, err := json.Marshal(request)
	require.NoError(t, err)

	return string(b)
}

func briefLinesIn(t *testing.T, system string) []string {
	t.Helper()

	var dcbExample string
	for _, example := range examples.All() {
		if example.Name == "dcb_model" {
			dcbExample = example.Source
		}
	}
	model, diagnostics := oracle.Parse(dcbExample, "dcb_model.emod")
	require.Empty(t, diagnostics)

	known := map[string]bool{}
	for _, line := range strings.Split(grounding.Text(), "\n") {
		known[line] = true
	}
	sent := map[string]bool{}
	for _, line := range strings.Split(system, "\n") {
		sent[line] = true
	}

	var briefLines []string
	for _, line := range strings.Split(dcb.SystemPrompt(model, "Fulfillment"), "\n") {
		if !known[line] {
			briefLines = append(briefLines, line)
		}
	}
	require.NotEmpty(t, briefLines)

	var found []string
	for _, line := range briefLines {
		if sent[line] {
			found = append(found, line)
		}
	}
	return found
}

func editOf(t *testing.T, service *desktop.AIService, request string) editAnswer {
	t.Helper()

	return editAnswerOf(t, service.Edit(context.Background(), request))
}

func editAnswerOf(t *testing.T, raw string) editAnswer {
	t.Helper()

	var answer editAnswer
	require.NoError(t, json.Unmarshal([]byte(raw), &answer))

	return answer
}

func mapKeys(values map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	return keys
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

func serviceWithNoModel(t *testing.T, getenv func(string) string) *desktop.AIService {
	t.Helper()

	return serviceShowing(t, getenv, nil)
}

func serviceShowing(t *testing.T, getenv func(string) string, menu desktop.AIMenu) *desktop.AIService {
	t.Helper()

	return desktop.NewAIService(getenv, func(context.Context, config.Config) (llm.Model, error) {
		t.Errorf("the service connected to a model")
		return nil, errors.New("this test gives the service no model")
	}, menu, nil)
}

func osCredentialStore(t *testing.T, keys map[string]string) {
	t.Helper()

	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	for name, key := range keys {
		require.NoError(t, keyring.Set("emod", name, key))
	}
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

func requestOf(t *testing.T, values map[string]string) string {
	t.Helper()

	request := map[string]map[string]string{}
	for key, value := range values {
		request[key] = map[string]string{"value": value}
	}
	b, err := json.Marshal(request)
	require.NoError(t, err)

	return string(b)
}

func saveOf(t *testing.T, service *desktop.AIService, values map[string]string) settingsAnswer {
	t.Helper()

	var answer settingsAnswer
	require.NoError(t, json.Unmarshal([]byte(service.SaveSettings(requestOf(t, values))), &answer))

	return answer
}

func checkOf(t *testing.T, service *desktop.AIService, values map[string]string) checkAnswer {
	t.Helper()

	return checkAnswerOf(t, service.CheckSettings(context.Background(), requestOf(t, values)))
}

func checkAnswerOf(t *testing.T, raw string) checkAnswer {
	t.Helper()

	var answer checkAnswer
	require.NoError(t, json.Unmarshal([]byte(raw), &answer))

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

func settingsAnswerOf(t *testing.T, raw string) settingsAnswer {
	t.Helper()

	var answer settingsAnswer
	require.NoError(t, json.Unmarshal([]byte(raw), &answer))

	return answer
}

func credentialsIn(t *testing.T, path string) map[string]string {
	t.Helper()

	var fileKeys map[string]string
	require.NoError(t, json.Unmarshal([]byte(contentOf(t, path)), &fileKeys))

	return fileKeys
}

func credentialsFileInHome(t *testing.T, configPath, contents string) string {
	t.Helper()

	path := filepath.Join(filepath.Dir(configPath), "credentials.json")
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))

	return path
}

func osKeysOf(t *testing.T, names ...string) map[string]string {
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

func keySourceAnswerOf(t *testing.T, raw string) keySourceAnswer {
	t.Helper()

	var answer keySourceAnswer
	require.NoError(t, json.Unmarshal([]byte(raw), &answer))

	return answer
}
