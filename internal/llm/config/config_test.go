//go:build unit

package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/stretchr/testify/require"
)

func TestConfig(t *testing.T) {
	t.Run("host", func(t *testing.T) {
		t.Run("an empty endpoint answers the API of the provider", func(t *testing.T) {
			hosts := map[string]string{}
			for _, provider := range []string{config.ProviderAnthropic, config.ProviderOpenAI} {
				hosts[provider] = config.Config{Provider: provider}.Host()
			}

			require.Equal(t, map[string]string{"anthropic": "the Anthropic API", "openai": "the OpenAI API"}, hosts)
		})

		t.Run("an endpoint URL answers its host and port, with no user, path or query", func(t *testing.T) {
			cfg := config.Config{Provider: config.ProviderOpenAI, Endpoint: "https://user:secret@gateway.example.com:8443/v1?token=8812"}

			require.Equal(t, "gateway.example.com:8443", cfg.Host())
		})

		t.Run("an endpoint that is not a URL answers no host", func(t *testing.T) {
			hosts := map[string]string{}
			for _, endpoint := range []string{"gateway.example.com/v1?token=8812", "http://[::1"} {
				hosts[endpoint] = config.Config{Provider: config.ProviderOpenAI, Endpoint: endpoint}.Host()
			}

			require.Equal(t, map[string]string{"gateway.example.com/v1?token=8812": "", "http://[::1": ""}, hosts)
		})
	})

	t.Run("tested tier", func(t *testing.T) {
		t.Run("emod tests its AI features on the anthropic provider only", func(t *testing.T) {
			tested := map[string]bool{}
			for _, provider := range []string{config.ProviderAnthropic, config.ProviderOpenAI} {
				tested[provider] = config.Config{Provider: provider}.InTestedTier()
			}

			require.Equal(t, map[string]bool{"anthropic": true, "openai": false}, tested)
		})
	})
}

func TestResolve(t *testing.T) {
	t.Run("precedence", func(t *testing.T) {
		t.Run("flag overrides env, file, and default for the same key", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_MODEL=from-file\n")
			getenv := mapEnv(map[string]string{"EMOD_AI_MODEL": "from-env", "EMOD_AI_API_KEY": "test-key"})

			cfg, err := config.Resolve(config.Flags{Model: "from-flag"}, getenv, path)

			require.NoError(t, err)
			require.Equal(t, "from-flag", cfg.Model)
		})

		t.Run("env overrides file and default when no flag is given", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_MODEL=from-file\n")
			getenv := mapEnv(map[string]string{"EMOD_AI_MODEL": "from-env", "EMOD_AI_API_KEY": "test-key"})

			cfg, err := config.Resolve(config.Flags{}, getenv, path)

			require.NoError(t, err)
			require.Equal(t, "from-env", cfg.Model)
		})

		t.Run("file overrides built-in default when neither flag nor env is given", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_MODEL=file-opus\nEMOD_AI_MODEL_CHEAP=file-haiku\nEMOD_AI_EFFORT=high\n")
			getenv := mapEnv(map[string]string{"EMOD_AI_API_KEY": "test-key"})

			cfg, err := config.Resolve(config.Flags{}, getenv, path)

			require.NoError(t, err)
			require.Equal(t, config.Config{
				Provider:     "anthropic",
				Model:        "file-opus",
				CheapModel:   "file-haiku",
				Effort:       llm.EffortHigh,
				Endpoint:     "",
				APIKey:       "test-key",
				APIKeySource: "EMOD_AI_API_KEY",
			}, cfg)
		})
	})

	t.Run("recognises keys", func(t *testing.T) {
		t.Run("reads every documented key from the environment", func(t *testing.T) {
			getenv := mapEnv(map[string]string{
				"EMOD_AI_PROVIDER":    "anthropic",
				"EMOD_AI_API_KEY":     "env-key",
				"EMOD_AI_MODEL":       "env-opus",
				"EMOD_AI_MODEL_CHEAP": "env-haiku",
				"EMOD_AI_EFFORT":      "xhigh",
				"EMOD_AI_ENDPOINT":    "https://env.example",
			})

			cfg, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.NoError(t, err)
			require.Equal(t, config.Config{
				Provider:     "anthropic",
				Model:        "env-opus",
				CheapModel:   "env-haiku",
				Effort:       llm.EffortXHigh,
				Endpoint:     "https://env.example",
				APIKey:       "env-key",
				APIKeySource: "EMOD_AI_API_KEY",
			}, cfg)
		})

		t.Run("reads every documented key except the API key from the file", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_MODEL=file-opus\nEMOD_AI_MODEL_CHEAP=file-haiku\nEMOD_AI_EFFORT=low\nEMOD_AI_ENDPOINT=https://file.example\n")
			getenv := mapEnv(map[string]string{"EMOD_AI_API_KEY": "env-key"})

			cfg, err := config.Resolve(config.Flags{}, getenv, path)

			require.NoError(t, err)
			require.Equal(t, config.Config{
				Provider:     "anthropic",
				Model:        "file-opus",
				CheapModel:   "file-haiku",
				Effort:       llm.EffortLow,
				Endpoint:     "https://file.example",
				APIKey:       "env-key",
				APIKeySource: "EMOD_AI_API_KEY",
			}, cfg)
		})
	})

	t.Run("opt-in", func(t *testing.T) {
		t.Run("reports that AI is not configured when no source sets any AI setting", func(t *testing.T) {
			cfg, err := config.Resolve(config.Flags{}, mapEnv(map[string]string{}), missingFile(t))

			require.ErrorIs(t, err, config.ErrNotConfigured)
			require.Equal(t, config.Config{}, cfg)
		})

		t.Run("reports that AI is not configured when the file sets nothing", func(t *testing.T) {
			path := writeFile(t, "# AI settings\n\n")

			_, err := config.Resolve(config.Flags{}, mapEnv(map[string]string{}), path)

			require.ErrorIs(t, err, config.ErrNotConfigured)
		})

		t.Run("ANTHROPIC_API_KEY alone does not turn AI on", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"ANTHROPIC_API_KEY": "key-for-another-tool"})

			_, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.ErrorIs(t, err, config.ErrNotConfigured)
		})

		t.Run("any one AI setting from any source turns AI on and then asks for the API key", func(t *testing.T) {
			cases := []struct {
				name  string
				flags config.Flags
				env   map[string]string
				file  string
			}{
				{name: "the provider flag", flags: config.Flags{Provider: "anthropic"}},
				{name: "the model flag", flags: config.Flags{Model: "flag-opus"}},
				{name: "the cheap model flag", flags: config.Flags{CheapModel: "flag-haiku"}},
				{name: "the effort flag", flags: config.Flags{Effort: "high"}},
				{name: "the endpoint flag", flags: config.Flags{Endpoint: "https://flag.example"}},
				{name: "the provider variable", env: map[string]string{"EMOD_AI_PROVIDER": "anthropic"}},
				{name: "the model variable", env: map[string]string{"EMOD_AI_MODEL": "env-opus"}},
				{name: "the cheap model variable", env: map[string]string{"EMOD_AI_MODEL_CHEAP": "env-haiku"}},
				{name: "the effort variable", env: map[string]string{"EMOD_AI_EFFORT": "low"}},
				{name: "the endpoint variable", env: map[string]string{"EMOD_AI_ENDPOINT": "https://env.example"}},
				{name: "the provider in the file", file: "EMOD_AI_PROVIDER=anthropic\n"},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					path := missingFile(t)
					if tc.file != "" {
						path = writeFile(t, tc.file)
					}

					_, err := config.Resolve(tc.flags, mapEnv(tc.env), path)

					require.Error(t, err)
					require.NotErrorIs(t, err, config.ErrNotConfigured)
					require.ErrorContains(t, err, "an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment")
				})
			}
		})
	})

	t.Run("API key", func(t *testing.T) {
		t.Run("takes the key from EMOD_AI_API_KEY before ANTHROPIC_API_KEY", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_API_KEY": "emod-key", "ANTHROPIC_API_KEY": "anthropic-key"})

			cfg, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.NoError(t, err)
			require.Equal(t, "emod-key", cfg.APIKey)
			require.Equal(t, "EMOD_AI_API_KEY", cfg.APIKeySource)
		})

		t.Run("takes the key from ANTHROPIC_API_KEY when another setting turns AI on", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_PROVIDER": "anthropic", "ANTHROPIC_API_KEY": "anthropic-key"})

			cfg, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.NoError(t, err)
			require.Equal(t, "anthropic-key", cfg.APIKey)
			require.Equal(t, "ANTHROPIC_API_KEY", cfg.APIKeySource)
		})

		t.Run("refuses a config file that holds the key, and does not repeat the key", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_API_KEY=secret-in-the-file\n")

			_, err := config.Resolve(config.Flags{}, mapEnv(map[string]string{}), path)

			require.ErrorContains(t, err, "config file "+path+" holds EMOD_AI_API_KEY")
			require.NotContains(t, err.Error(), "secret-in-the-file")
		})
	})

	t.Run("provider validation", func(t *testing.T) {
		t.Run("rejects a provider that is not anthropic or openai and names the accepted providers", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_PROVIDER": "bedrock", "EMOD_AI_API_KEY": "test-key"})

			_, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.ErrorContains(t, err, `EMOD_AI_PROVIDER has an invalid value "bedrock": accepted providers are anthropic and openai`)
		})
	})

	t.Run("openai provider", func(t *testing.T) {
		t.Run("takes the key from OPENAI_API_KEY when EMOD_AI_API_KEY is not set", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_PROVIDER": "openai", "EMOD_AI_MODEL": "gpt-test", "OPENAI_API_KEY": "openai-key"})

			cfg, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.NoError(t, err)
			require.Equal(t, "openai-key", cfg.APIKey)
			require.Equal(t, "OPENAI_API_KEY", cfg.APIKeySource)
		})

		t.Run("needs no API key, because a local server needs none", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_PROVIDER": "openai", "EMOD_AI_MODEL": "llama3.1", "EMOD_AI_ENDPOINT": "http://localhost:11434/v1"})

			cfg, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.NoError(t, err)
			require.Equal(t, config.Config{
				Provider:     "openai",
				Model:        "llama3.1",
				CheapModel:   "llama3.1",
				Effort:       llm.EffortMedium,
				Endpoint:     "http://localhost:11434/v1",
				APIKey:       "",
				APIKeySource: "",
			}, cfg)
		})

		t.Run("does not send ANTHROPIC_API_KEY to an OpenAI-compatible server", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_PROVIDER": "openai", "EMOD_AI_MODEL": "gpt-test", "ANTHROPIC_API_KEY": "anthropic-key"})

			cfg, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.NoError(t, err)
			require.Empty(t, cfg.APIKey)
		})

		t.Run("requires a model and names EMOD_AI_MODEL", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_PROVIDER": "openai"})

			_, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.ErrorContains(t, err, "EMOD_AI_MODEL is required for the openai provider")
		})

		t.Run("OPENAI_API_KEY alone does not turn AI on", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"OPENAI_API_KEY": "key-for-another-tool"})

			_, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.ErrorIs(t, err, config.ErrNotConfigured)
		})
	})

	t.Run("effort validation", func(t *testing.T) {
		t.Run("rejects an unaccepted effort naming the key and accepted levels", func(t *testing.T) {
			getenv := mapEnv(map[string]string{
				"EMOD_AI_API_KEY": "test-key",
				"EMOD_AI_EFFORT":  "ultra",
			})

			_, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.Error(t, err)
			msg := err.Error()
			require.Contains(t, msg, "EMOD_AI_EFFORT")
			require.Contains(t, msg, "low")
			require.Contains(t, msg, "medium")
			require.Contains(t, msg, "high")
			require.Contains(t, msg, "xhigh")
		})

		t.Run("reports an unaccepted effort before a missing API key, because the settings are checked before the key", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_PROVIDER": "anthropic", "EMOD_AI_EFFORT": "ultra"})

			_, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.ErrorContains(t, err, `EMOD_AI_EFFORT has an invalid value "ultra"`)
		})
	})

	t.Run("defaults", func(t *testing.T) {
		t.Run("applies the provider, the default models and medium effort when only the API key is supplied", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_API_KEY": "test-key"})

			cfg, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.NoError(t, err)
			require.Equal(t, config.Config{
				Provider:     "anthropic",
				Model:        "claude-opus-4-8",
				CheapModel:   "claude-haiku-4-5",
				Effort:       llm.EffortMedium,
				Endpoint:     "",
				APIKey:       "test-key",
				APIKeySource: "EMOD_AI_API_KEY",
			}, cfg)
		})
	})

	t.Run("endpoint", func(t *testing.T) {
		t.Run("carries the endpoint through when set", func(t *testing.T) {
			getenv := mapEnv(map[string]string{
				"EMOD_AI_API_KEY":  "test-key",
				"EMOD_AI_ENDPOINT": "https://gateway.internal",
			})

			cfg, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.NoError(t, err)
			require.Equal(t, "https://gateway.internal", cfg.Endpoint)
		})

		t.Run("leaves the endpoint empty when no source provides it", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_API_KEY": "test-key"})

			cfg, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.NoError(t, err)
			require.Equal(t, "", cfg.Endpoint)
		})
	})

	t.Run("file", func(t *testing.T) {
		t.Run("treats a missing file as no file values", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"EMOD_AI_API_KEY": "test-key"})

			cfg, err := config.Resolve(config.Flags{}, getenv, missingFile(t))

			require.NoError(t, err)
			require.Equal(t, "claude-opus-4-8", cfg.Model)
		})

		t.Run("reads a value without the spaces and the pair of quotes around it", func(t *testing.T) {
			cases := []struct {
				name  string
				line  string
				model string
			}{
				{name: "spaces around the key and the value", line: "  EMOD_AI_MODEL  =   file-opus  ", model: "file-opus"},
				{name: "double quotes", line: `EMOD_AI_MODEL="file-opus"`, model: "file-opus"},
				{name: "single quotes", line: `EMOD_AI_MODEL='file-opus'`, model: "file-opus"},
				{name: "spaces outside the quotes", line: `EMOD_AI_MODEL = "file-opus" `, model: "file-opus"},
				{name: "spaces inside the quotes stay", line: `EMOD_AI_MODEL=" file opus "`, model: " file opus "},
				{name: "a quote with no match at the other end stays", line: `EMOD_AI_MODEL="file-opus`, model: `"file-opus`},
				{name: "two different quotes stay", line: `EMOD_AI_MODEL="file-opus'`, model: `"file-opus'`},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					path := writeFile(t, tc.line+"\n")
					getenv := mapEnv(map[string]string{"EMOD_AI_API_KEY": "test-key"})

					cfg, err := config.Resolve(config.Flags{}, getenv, path)

					require.NoError(t, err)
					require.Equal(t, tc.model, cfg.Model)
				})
			}
		})

		t.Run("refuses an API key in the file also with spaces and quotes", func(t *testing.T) {
			path := writeFile(t, ` EMOD_AI_API_KEY = "secret-in-the-file"`+"\n")

			_, err := config.Resolve(config.Flags{}, mapEnv(map[string]string{}), path)

			require.ErrorContains(t, err, "holds EMOD_AI_API_KEY")
			require.NotContains(t, err.Error(), "secret-in-the-file")
		})

		t.Run("names a line it cannot parse by its number and not by its text", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_MODEL=file-opus\nEMOD_AI_API_KEY sk-ant-api03-4417\n")

			_, err := config.Resolve(config.Flags{}, mapEnv(map[string]string{}), path)

			require.ErrorContains(t, err, "line 2")
			require.NotContains(t, err.Error(), "4417")
		})

		t.Run("returns a clear error when the file is malformed", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_MODEL=file-opus\nthis line has no equals sign\n")
			getenv := mapEnv(map[string]string{})

			_, err := config.Resolve(config.Flags{}, getenv, path)

			require.Error(t, err)
			require.Contains(t, err.Error(), path)
		})
	})
}

func TestResolveSettings(t *testing.T) {
	t.Run("refusals", func(t *testing.T) {
		cases := []struct {
			name     string
			settings config.Settings
			refusal  string
		}{
			{
				name:     "an unknown provider",
				settings: config.Settings{Provider: config.Setting{Value: "bedrock"}},
				refusal:  `EMOD_AI_PROVIDER has an invalid value "bedrock": accepted providers are anthropic and openai`,
			},
			{
				name:     "an unknown effort",
				settings: config.Settings{Provider: config.Setting{Value: "anthropic"}, Effort: config.Setting{Value: "ultra"}},
				refusal:  `EMOD_AI_EFFORT has an invalid value "ultra": accepted levels are low, medium, high, xhigh`,
			},
			{
				name:     "the openai provider with no model",
				settings: config.Settings{Provider: config.Setting{Value: "openai"}},
				refusal:  "EMOD_AI_MODEL is required for the openai provider: set it with the --ai-model flag, the EMOD_AI_MODEL environment variable, or the ~/.config/emod/config file",
			},
		}

		for _, tc := range cases {
			t.Run("refuses "+tc.name+" with the message of Resolve, also with no API key", func(t *testing.T) {
				cfg, err := config.ResolveSettings(tc.settings, mapEnv(map[string]string{}))

				require.EqualError(t, err, tc.refusal)
				require.Equal(t, config.Config{}, cfg)
			})
		}
	})

	t.Run("API key", func(t *testing.T) {
		t.Run("resolves anthropic settings with no API key in the environment, with no key and no source of a key", func(t *testing.T) {
			settings := config.Settings{Provider: config.Setting{Value: "anthropic"}, Model: config.Setting{Value: "claude-model"}}

			cfg, err := config.ResolveSettings(settings, mapEnv(map[string]string{"OPENAI_API_KEY": "openai-key"}))

			require.NoError(t, err)
			require.Equal(t, config.Config{
				Provider:   "anthropic",
				Model:      "claude-model",
				CheapModel: "claude-haiku-4-5",
				Effort:     llm.EffortMedium,
			}, cfg)
		})

		t.Run("takes the API key and its source from the environment as Resolve does", func(t *testing.T) {
			cases := []struct {
				name   string
				env    map[string]string
				key    string
				source string
			}{
				{name: "EMOD_AI_API_KEY before ANTHROPIC_API_KEY", env: map[string]string{"EMOD_AI_API_KEY": "emod-key", "ANTHROPIC_API_KEY": "anthropic-key"}, key: "emod-key", source: "EMOD_AI_API_KEY"},
				{name: "ANTHROPIC_API_KEY for the anthropic provider", env: map[string]string{"ANTHROPIC_API_KEY": "anthropic-key", "OPENAI_API_KEY": "openai-key"}, key: "anthropic-key", source: "ANTHROPIC_API_KEY"},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					settings := config.Settings{Provider: config.Setting{Value: "anthropic"}}

					cfg, err := config.ResolveSettings(settings, mapEnv(tc.env))

					require.NoError(t, err)
					require.Equal(t, tc.key, cfg.APIKey)
					require.Equal(t, tc.source, cfg.APIKeySource)
				})
			}
		})

		t.Run("sends the openai provider OPENAI_API_KEY and never ANTHROPIC_API_KEY", func(t *testing.T) {
			cases := []struct {
				name   string
				env    map[string]string
				key    string
				source string
			}{
				{name: "OPENAI_API_KEY", env: map[string]string{"OPENAI_API_KEY": "openai-key", "ANTHROPIC_API_KEY": "anthropic-key"}, key: "openai-key", source: "OPENAI_API_KEY"},
				{name: "no key when only ANTHROPIC_API_KEY is set", env: map[string]string{"ANTHROPIC_API_KEY": "anthropic-key"}},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					settings := config.Settings{Provider: config.Setting{Value: "openai"}, Model: config.Setting{Value: "gpt-test"}}

					cfg, err := config.ResolveSettings(settings, mapEnv(tc.env))

					require.NoError(t, err)
					require.Equal(t, tc.key, cfg.APIKey)
					require.Equal(t, tc.source, cfg.APIKeySource)
				})
			}
		})
	})

	t.Run("opt-in", func(t *testing.T) {
		t.Run("answers ErrNotConfigured for no setting and no EMOD_AI_API_KEY", func(t *testing.T) {
			getenv := mapEnv(map[string]string{"ANTHROPIC_API_KEY": "key-for-another-tool", "OPENAI_API_KEY": "key-for-another-tool"})

			cfg, err := config.ResolveSettings(config.Settings{}, getenv)

			require.ErrorIs(t, err, config.ErrNotConfigured)
			require.Equal(t, config.Config{}, cfg)
		})

		t.Run("resolves EMOD_AI_API_KEY alone to the defaults of the anthropic provider", func(t *testing.T) {
			cfg, err := config.ResolveSettings(config.Settings{}, mapEnv(map[string]string{"EMOD_AI_API_KEY": "emod-key"}))

			require.NoError(t, err)
			require.Equal(t, config.Config{
				Provider:     "anthropic",
				Model:        "claude-opus-4-8",
				CheapModel:   "claude-haiku-4-5",
				Effort:       llm.EffortMedium,
				APIKey:       "emod-key",
				APIKeySource: "EMOD_AI_API_KEY",
			}, cfg)
		})
	})

	t.Run("values", func(t *testing.T) {
		t.Run("gives each setting its own value", func(t *testing.T) {
			settings := config.Settings{
				Provider:   config.Setting{Value: "openai"},
				Endpoint:   config.Setting{Value: "http://localhost:11434/v1"},
				Model:      config.Setting{Value: "llama3.1"},
				CheapModel: config.Setting{Value: "llama3.2"},
				Effort:     config.Setting{Value: "xhigh"},
			}

			cfg, err := config.ResolveSettings(settings, mapEnv(map[string]string{}))

			require.NoError(t, err)
			require.Equal(t, config.Config{
				Provider:   "openai",
				Model:      "llama3.1",
				CheapModel: "llama3.2",
				Effort:     llm.EffortXHigh,
				Endpoint:   "http://localhost:11434/v1",
			}, cfg)
		})

		t.Run("gives each provider the defaults of Resolve", func(t *testing.T) {
			cases := []struct {
				name     string
				settings config.Settings
				want     config.Config
			}{
				{
					name:     "the anthropic provider",
					settings: config.Settings{Effort: config.Setting{Value: "low"}},
					want:     config.Config{Provider: "anthropic", Model: "claude-opus-4-8", CheapModel: "claude-haiku-4-5", Effort: llm.EffortLow},
				},
				{
					name:     "the openai provider",
					settings: config.Settings{Provider: config.Setting{Value: "openai"}, Model: config.Setting{Value: "gpt-test"}},
					want:     config.Config{Provider: "openai", Model: "gpt-test", CheapModel: "gpt-test", Effort: llm.EffortMedium},
				},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					cfg, err := config.ResolveSettings(tc.settings, mapEnv(map[string]string{}))

					require.NoError(t, err)
					require.Equal(t, tc.want, cfg)
				})
			}
		})
	})
}

func TestRequireAPIKey(t *testing.T) {
	t.Run("anthropic", func(t *testing.T) {
		t.Run("refuses a configuration with no key with the message of Resolve", func(t *testing.T) {
			err := config.RequireAPIKey(config.Config{Provider: "anthropic", Model: "claude-opus-4-8"})

			require.EqualError(t, err, "an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment")
		})

		t.Run("accepts a configuration with a key", func(t *testing.T) {
			err := config.RequireAPIKey(config.Config{Provider: "anthropic", APIKey: "anthropic-key", APIKeySource: "ANTHROPIC_API_KEY"})

			require.NoError(t, err)
		})
	})

	t.Run("openai", func(t *testing.T) {
		t.Run("accepts a configuration with no key, because a local server needs none", func(t *testing.T) {
			err := config.RequireAPIKey(config.Config{Provider: "openai", Model: "llama3.1"})

			require.NoError(t, err)
		})
	})
}

func TestAPIKeySources(t *testing.T) {
	t.Run("sources", func(t *testing.T) {
		t.Run("names EMOD_AI_API_KEY for each provider when it holds a key", func(t *testing.T) {
			sources := config.APIKeySources(mapEnv(map[string]string{"EMOD_AI_API_KEY": "emod-key", "ANTHROPIC_API_KEY": "anthropic-key", "OPENAI_API_KEY": "openai-key"}))

			require.Equal(t, map[string]string{"anthropic": "EMOD_AI_API_KEY", "openai": "EMOD_AI_API_KEY"}, sources)
		})

		t.Run("names the variable of each provider when only that variable holds a key", func(t *testing.T) {
			sources := config.APIKeySources(mapEnv(map[string]string{"ANTHROPIC_API_KEY": "anthropic-key", "OPENAI_API_KEY": "openai-key"}))

			require.Equal(t, map[string]string{"anthropic": "ANTHROPIC_API_KEY", "openai": "OPENAI_API_KEY"}, sources)
		})

		t.Run("answers no source for a provider whose variable holds no key", func(t *testing.T) {
			sources := config.APIKeySources(mapEnv(map[string]string{"OPENAI_API_KEY": "openai-key"}))

			require.Equal(t, map[string]string{"anthropic": "", "openai": "OPENAI_API_KEY"}, sources)
		})
	})
}

func TestSettings(t *testing.T) {
	t.Run("with variables", func(t *testing.T) {
		t.Run("gives each setting the value of its variable, and names the variable", func(t *testing.T) {
			settings := config.Settings{
				Provider:   config.Setting{Value: "anthropic"},
				Endpoint:   config.Setting{Value: "https://requested.example"},
				Model:      config.Setting{Value: "requested-model"},
				CheapModel: config.Setting{Value: "requested-cheap"},
				Effort:     config.Setting{Value: "low"},
			}
			getenv := mapEnv(map[string]string{
				"EMOD_AI_PROVIDER":    "openai",
				"EMOD_AI_ENDPOINT":    "https://env.example",
				"EMOD_AI_MODEL":       "env-model",
				"EMOD_AI_MODEL_CHEAP": "env-cheap",
				"EMOD_AI_EFFORT":      "high",
			})

			require.Equal(t, map[string]source{
				"provider":    {Value: "openai", Variable: "EMOD_AI_PROVIDER"},
				"endpoint":    {Value: "https://env.example", Variable: "EMOD_AI_ENDPOINT"},
				"model":       {Value: "env-model", Variable: "EMOD_AI_MODEL"},
				"cheap_model": {Value: "env-cheap", Variable: "EMOD_AI_MODEL_CHEAP"},
				"effort":      {Value: "high", Variable: "EMOD_AI_EFFORT"},
			}, sourcesOf(settings.WithVariables(getenv)))
		})

		t.Run("keeps the value of each setting that no variable gives, and names no variable", func(t *testing.T) {
			settings := config.Settings{
				Provider:   config.Setting{Value: "openai"},
				Endpoint:   config.Setting{Value: "http://localhost:11434/v1"},
				Model:      config.Setting{Value: "llama3.1"},
				CheapModel: config.Setting{Value: "llama3.2"},
				Effort:     config.Setting{Value: "xhigh", Variable: "EMOD_AI_EFFORT"},
			}
			getenv := mapEnv(map[string]string{"EMOD_AI_MODEL": "env-model"})

			require.Equal(t, map[string]source{
				"provider":    {Value: "openai"},
				"endpoint":    {Value: "http://localhost:11434/v1"},
				"model":       {Value: "env-model", Variable: "EMOD_AI_MODEL"},
				"cheap_model": {Value: "llama3.2"},
				"effort":      {Value: "xhigh"},
			}, sourcesOf(settings.WithVariables(getenv)))
		})
	})
}

func TestReadSettings(t *testing.T) {
	t.Run("sources", func(t *testing.T) {
		t.Run("a variable wins over the config file for each setting and names the variable", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_ENDPOINT=https://file.example\nEMOD_AI_MODEL=file-model\nEMOD_AI_MODEL_CHEAP=file-cheap\nEMOD_AI_EFFORT=low\n")
			getenv := mapEnv(map[string]string{
				"EMOD_AI_PROVIDER":    "openai",
				"EMOD_AI_ENDPOINT":    "https://env.example",
				"EMOD_AI_MODEL":       "env-model",
				"EMOD_AI_MODEL_CHEAP": "env-cheap",
				"EMOD_AI_EFFORT":      "high",
			})

			settings, err := config.ReadSettings(getenv, path)

			require.NoError(t, err)
			require.Equal(t, map[string]source{
				"provider":    {Value: "openai", Variable: "EMOD_AI_PROVIDER"},
				"endpoint":    {Value: "https://env.example", Variable: "EMOD_AI_ENDPOINT"},
				"model":       {Value: "env-model", Variable: "EMOD_AI_MODEL"},
				"cheap_model": {Value: "env-cheap", Variable: "EMOD_AI_MODEL_CHEAP"},
				"effort":      {Value: "high", Variable: "EMOD_AI_EFFORT"},
			}, sourcesOf(settings))
		})

		t.Run("a value that only the config file gives names no variable", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_ENDPOINT=https://file.example\nEMOD_AI_MODEL=file-model\nEMOD_AI_MODEL_CHEAP=file-cheap\nEMOD_AI_EFFORT=low\n")

			settings, err := config.ReadSettings(mapEnv(map[string]string{}), path)

			require.NoError(t, err)
			require.Equal(t, map[string]source{
				"provider":    {Value: "openai"},
				"endpoint":    {Value: "https://file.example"},
				"model":       {Value: "file-model"},
				"cheap_model": {Value: "file-cheap"},
				"effort":      {Value: "low"},
			}, sourcesOf(settings))
		})

		t.Run("a variable names only the setting it gives", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_MODEL=file-model\nEMOD_AI_EFFORT=low\n")
			getenv := mapEnv(map[string]string{"EMOD_AI_MODEL_CHEAP": "env-cheap"})

			settings, err := config.ReadSettings(getenv, path)

			require.NoError(t, err)
			require.Equal(t, map[string]source{
				"provider":    {},
				"endpoint":    {},
				"model":       {Value: "file-model"},
				"cheap_model": {Value: "env-cheap", Variable: "EMOD_AI_MODEL_CHEAP"},
				"effort":      {Value: "low"},
			}, sourcesOf(settings))
		})
	})

	t.Run("defaults", func(t *testing.T) {
		t.Run("a setting that no source gives has no value, the default of the anthropic provider, and the default of each provider", func(t *testing.T) {
			settings, err := config.ReadSettings(mapEnv(map[string]string{}), missingFile(t))

			require.NoError(t, err)
			require.Equal(t, config.Settings{
				Provider:   config.Setting{Default: "anthropic", Defaults: map[string]string{"anthropic": "anthropic", "openai": "anthropic"}},
				Endpoint:   config.Setting{Defaults: map[string]string{"anthropic": "", "openai": ""}},
				Model:      config.Setting{Default: "claude-opus-4-8", Defaults: map[string]string{"anthropic": "claude-opus-4-8", "openai": ""}},
				CheapModel: config.Setting{Default: "claude-haiku-4-5", Defaults: map[string]string{"anthropic": "claude-haiku-4-5", "openai": ""}},
				Effort:     config.Setting{Default: "medium", Defaults: map[string]string{"anthropic": "medium", "openai": "medium"}},
			}, settings)
		})

		t.Run("the openai provider has no default model and uses the model as the default cheap model", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_PROVIDER=openai\n")
			getenv := mapEnv(map[string]string{"EMOD_AI_MODEL": "gpt-env"})

			settings, err := config.ReadSettings(getenv, path)

			require.NoError(t, err)
			require.Equal(t, config.Setting{Value: "gpt-env", Variable: "EMOD_AI_MODEL", Defaults: map[string]string{"anthropic": "claude-opus-4-8", "openai": ""}}, settings.Model)
			require.Equal(t, config.Setting{Default: "gpt-env", Defaults: map[string]string{"anthropic": "claude-haiku-4-5", "openai": "gpt-env"}}, settings.CheapModel)
		})

		t.Run("a provider that the configuration does not know has no default model and no default cheap model", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_PROVIDER=bedrock\nEMOD_AI_MODEL=file-model\n")

			settings, err := config.ReadSettings(mapEnv(map[string]string{}), path)

			require.NoError(t, err)
			require.Equal(t, config.Setting{Value: "file-model", Defaults: map[string]string{"anthropic": "claude-opus-4-8", "openai": ""}}, settings.Model)
			require.Equal(t, config.Setting{Defaults: map[string]string{"anthropic": "claude-haiku-4-5", "openai": "file-model"}}, settings.CheapModel)
		})
	})

	t.Run("answers a configuration that Resolve refuses", func(t *testing.T) {
		cases := []struct {
			name    string
			env     map[string]string
			file    string
			refusal string
			want    map[string]source
		}{
			{
				name:    "no API key in the environment for the anthropic provider",
				env:     map[string]string{"EMOD_AI_PROVIDER": "anthropic"},
				refusal: "an API key is required",
				want:    map[string]source{"provider": {Value: "anthropic", Variable: "EMOD_AI_PROVIDER"}, "endpoint": {}, "model": {}, "cheap_model": {}, "effort": {}},
			},
			{
				name:    "an unknown effort",
				env:     map[string]string{"EMOD_AI_API_KEY": "test-key"},
				file:    "EMOD_AI_EFFORT=ultra\n",
				refusal: `EMOD_AI_EFFORT has an invalid value "ultra"`,
				want:    map[string]source{"provider": {}, "endpoint": {}, "model": {}, "cheap_model": {}, "effort": {Value: "ultra"}},
			},
			{
				name:    "an unknown provider",
				file:    "EMOD_AI_PROVIDER=bedrock\n",
				refusal: `EMOD_AI_PROVIDER has an invalid value "bedrock"`,
				want:    map[string]source{"provider": {Value: "bedrock"}, "endpoint": {}, "model": {}, "cheap_model": {}, "effort": {}},
			},
			{
				name:    "the openai provider with no model",
				file:    "EMOD_AI_PROVIDER=openai\n",
				refusal: "EMOD_AI_MODEL is required for the openai provider",
				want:    map[string]source{"provider": {Value: "openai"}, "endpoint": {}, "model": {}, "cheap_model": {}, "effort": {}},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, refused := config.Resolve(config.Flags{}, mapEnv(tc.env), writeFile(t, tc.file))
				require.ErrorContains(t, refused, tc.refusal)

				settings, err := config.ReadSettings(mapEnv(tc.env), writeFile(t, tc.file))

				require.NoError(t, err)
				require.Equal(t, tc.want, sourcesOf(settings))
			})
		}
	})

	t.Run("config file", func(t *testing.T) {
		t.Run("refuses a config file that holds the API key with the message of Resolve, and does not repeat the key", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_API_KEY=secret-in-the-file\n")
			getenv := mapEnv(map[string]string{})

			_, err := config.ReadSettings(getenv, path)

			_, resolveErr := config.Resolve(config.Flags{}, getenv, path)
			require.ErrorContains(t, err, "config file "+path+" holds EMOD_AI_API_KEY")
			require.EqualError(t, err, resolveErr.Error())
			require.NotContains(t, err.Error(), "secret-in-the-file")
		})

		t.Run("reports a config file that cannot be parsed and names it", func(t *testing.T) {
			path := writeFile(t, "this line has no equals sign\n")

			_, err := config.ReadSettings(mapEnv(map[string]string{}), path)

			require.ErrorContains(t, err, path)
		})
	})
}

func TestLoad(t *testing.T) {
	t.Run("file", func(t *testing.T) {
		t.Run("reads the config file in the home directory", func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			path := filepath.Join(home, ".config", "emod", "config")
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, []byte("EMOD_AI_API_KEY=secret-in-the-file\n"), 0o600))

			_, err := config.Load(config.Flags{})

			require.ErrorContains(t, err, "config file "+path+" holds EMOD_AI_API_KEY")
		})
	})

	t.Run("home", func(t *testing.T) {
		t.Run("reports that the config file cannot be found without a home directory", func(t *testing.T) {
			t.Setenv("HOME", "")

			_, err := config.Load(config.Flags{Model: "claude-opus-4-8"})

			require.ErrorContains(t, err, "determining home directory for ~/.config/emod/config")
		})
	})
}

func mapEnv(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func writeFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "emod")
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	return path
}

func missingFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "does-not-exist")
}

type source struct {
	Value    string
	Variable string
}

func sourcesOf(settings config.Settings) map[string]source {
	return map[string]source{
		"provider":    {Value: settings.Provider.Value, Variable: settings.Provider.Variable},
		"endpoint":    {Value: settings.Endpoint.Value, Variable: settings.Endpoint.Variable},
		"model":       {Value: settings.Model.Value, Variable: settings.Model.Variable},
		"cheap_model": {Value: settings.CheapModel.Value, Variable: settings.CheapModel.Variable},
		"effort":      {Value: settings.Effort.Value, Variable: settings.Effort.Variable},
	}
}
