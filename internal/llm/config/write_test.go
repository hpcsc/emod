//go:build unit

package config_test

import (
	"os"
	"testing"

	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/stretchr/testify/require"
)

func TestWriteSettings(t *testing.T) {
	t.Run("lines", func(t *testing.T) {
		t.Run("keeps each comment, blank line and key that the settings do not hold, in its order", func(t *testing.T) {
			path := writeFile(t, "# emod AI settings\n\nOTHER_TOOL=keep me\n  # an indented comment\nEMOD_AI_MODEL=old-model\n\t\nLAST_TOOL = 'also kept'\n")

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.NoError(t, err)
			require.Equal(t, "# emod AI settings\n\nOTHER_TOOL=keep me\n  # an indented comment\nEMOD_AI_MODEL=new-model\n\t\nLAST_TOOL = 'also kept'\n", contentOf(t, path))
		})

		t.Run("gives a key that the file holds its value in the place of its line", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_PROVIDER=openai\n# between\n  EMOD_AI_MODEL = \"old-model\"\nOTHER_TOOL=keep me\n")

			err := config.WriteSettings(path, config.Settings{
				Provider: config.Setting{Value: "anthropic"},
				Model:    config.Setting{Value: "new-model"},
			})

			require.NoError(t, err)
			require.Equal(t, "EMOD_AI_PROVIDER=anthropic\n# between\nEMOD_AI_MODEL=new-model\nOTHER_TOOL=keep me\n", contentOf(t, path))
		})

		t.Run("adds each key that the file does not hold after the last line, in the order of the settings", func(t *testing.T) {
			path := writeFile(t, "# settings\nEMOD_AI_MODEL=kept-model\n")

			err := config.WriteSettings(path, config.Settings{
				Provider:   config.Setting{Value: "openai"},
				Endpoint:   config.Setting{Value: "http://localhost:11434/v1"},
				Model:      config.Setting{Value: "kept-model"},
				CheapModel: config.Setting{Value: "cheap-model"},
				Effort:     config.Setting{Value: "high"},
			})

			require.NoError(t, err)
			require.Equal(t, "# settings\nEMOD_AI_MODEL=kept-model\nEMOD_AI_PROVIDER=openai\nEMOD_AI_ENDPOINT=http://localhost:11434/v1\nEMOD_AI_MODEL_CHEAP=cheap-model\nEMOD_AI_EFFORT=high\n", contentOf(t, path))
		})

		t.Run("starts a new line for an added key when the last line has no line break, so that a comment does not hold the key", func(t *testing.T) {
			path := writeFile(t, "#")

			err := config.WriteSettings(path, config.Settings{Effort: config.Setting{Value: "high"}})

			require.NoError(t, err)
			require.Equal(t, "#\nEMOD_AI_EFFORT=high\n", contentOf(t, path))
		})

		t.Run("keeps the line break of each line it replaces", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_PROVIDER=openai\r\nEMOD_AI_MODEL=old-model")

			err := config.WriteSettings(path, config.Settings{
				Provider: config.Setting{Value: "anthropic"},
				Model:    config.Setting{Value: "new-model"},
			})

			require.NoError(t, err)
			require.Equal(t, "EMOD_AI_PROVIDER=anthropic\r\nEMOD_AI_MODEL=new-model", contentOf(t, path))
		})
	})

	t.Run("values", func(t *testing.T) {
		t.Run("leaves no line for a key whose value is empty", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_ENDPOINT=https://old.example\n# kept\nEMOD_AI_EFFORT=high\n")

			err := config.WriteSettings(path, config.Settings{Effort: config.Setting{Value: "high"}})

			require.NoError(t, err)
			require.Equal(t, "# kept\nEMOD_AI_EFFORT=high\n", contentOf(t, path))
		})

		t.Run("gives a key that the file holds twice one line, in the place of the line that the configuration reads", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_MODEL=first-model\n# note\nEMOD_AI_MODEL=second-model\n")

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "third-model"}})

			require.NoError(t, err)
			require.Equal(t, "# note\nEMOD_AI_MODEL=third-model\n", contentOf(t, path))
		})

		t.Run("reads back each value that it writes", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_PROVIDER=anthropic\nEMOD_AI_MODEL=first-model\nEMOD_AI_MODEL=second-model\n")

			err := config.WriteSettings(path, config.Settings{
				Provider:   config.Setting{Value: "openai"},
				Endpoint:   config.Setting{Value: "https://gateway.example/v1?team=#7"},
				Model:      config.Setting{Value: "my model"},
				CheapModel: config.Setting{Value: `"half-quoted`},
				Effort:     config.Setting{Value: "low"},
			})

			require.NoError(t, err)
			settings, err := config.ReadSettings(mapEnv(map[string]string{}), path)
			require.NoError(t, err)
			require.Equal(t, map[string]source{
				"provider":    {Value: "openai"},
				"endpoint":    {Value: "https://gateway.example/v1?team=#7"},
				"model":       {Value: "my model"},
				"cheap_model": {Value: `"half-quoted`},
				"effort":      {Value: "low"},
			}, sourcesOf(settings))
		})

		t.Run("refuses a value that does not read back as the same value, and the file keeps its bytes", func(t *testing.T) {
			cases := []struct {
				name     string
				settings config.Settings
				refusal  string
			}{
				{name: "a line break", settings: config.Settings{Endpoint: config.Setting{Value: "https://one.example\nEMOD_AI_PROVIDER=openai"}}, refusal: `EMOD_AI_ENDPOINT has an invalid value "https://one.example\nEMOD_AI_PROVIDER=openai": the config file cannot hold a value with a line break`},
				{name: "a carriage return", settings: config.Settings{Model: config.Setting{Value: "first\rsecond"}}, refusal: `EMOD_AI_MODEL has an invalid value "first\rsecond": the config file cannot hold a value with a line break`},
				{name: "a space before it", settings: config.Settings{Provider: config.Setting{Value: " openai"}}, refusal: `EMOD_AI_PROVIDER has an invalid value " openai": the config file cannot hold a value with spaces around it`},
				{name: "a tab after it", settings: config.Settings{CheapModel: config.Setting{Value: "cheap-model\t"}}, refusal: `EMOD_AI_MODEL_CHEAP has an invalid value "cheap-model\t": the config file cannot hold a value with spaces around it`},
				{name: "a pair of double quotes", settings: config.Settings{Effort: config.Setting{Value: `"high"`}}, refusal: `EMOD_AI_EFFORT has an invalid value "\"high\"": the config file cannot hold a value with a pair of quotes around it`},
				{name: "a pair of single quotes", settings: config.Settings{Model: config.Setting{Value: "'my-model'"}}, refusal: `EMOD_AI_MODEL has an invalid value "'my-model'": the config file cannot hold a value with a pair of quotes around it`},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					original := "# settings\nEMOD_AI_PROVIDER=anthropic\n"
					path := writeFile(t, original)

					err := config.WriteSettings(path, tc.settings)

					require.EqualError(t, err, tc.refusal)
					require.Equal(t, original, contentOf(t, path))
				})
			}
		})
	})

	t.Run("variables", func(t *testing.T) {
		t.Run("keeps the line of a setting that a variable gives, byte for byte", func(t *testing.T) {
			path := writeFile(t, "  EMOD_AI_MODEL = 'from-file'  \nEMOD_AI_EFFORT=low\n")

			err := config.WriteSettings(path, config.Settings{
				Model:  config.Setting{Value: "from-env", Variable: "EMOD_AI_MODEL"},
				Effort: config.Setting{Value: "high"},
			})

			require.NoError(t, err)
			require.Equal(t, "  EMOD_AI_MODEL = 'from-file'  \nEMOD_AI_EFFORT=high\n", contentOf(t, path))
		})

		t.Run("adds no line for a setting that a variable gives and the file does not hold", func(t *testing.T) {
			path := writeFile(t, "# settings\n")

			err := config.WriteSettings(path, config.Settings{
				Provider: config.Setting{Value: "openai", Variable: "EMOD_AI_PROVIDER"},
				Model:    config.Setting{Value: "gpt-test"},
			})

			require.NoError(t, err)
			require.Equal(t, "# settings\nEMOD_AI_MODEL=gpt-test\n", contentOf(t, path))
		})

		t.Run("does not refuse a value that a variable gives, because it is not written", func(t *testing.T) {
			path := writeFile(t, "EMOD_AI_EFFORT=low\n")

			err := config.WriteSettings(path, config.Settings{
				Model:  config.Setting{Value: " spaced-model ", Variable: "EMOD_AI_MODEL"},
				Effort: config.Setting{Value: "high"},
			})

			require.NoError(t, err)
			require.Equal(t, "EMOD_AI_EFFORT=high\n", contentOf(t, path))
		})
	})

	t.Run("file", func(t *testing.T) {
		t.Run("creates a missing file with the values", func(t *testing.T) {
			path := missingFile(t)

			err := config.WriteSettings(path, config.Settings{
				Provider: config.Setting{Value: "openai"},
				Model:    config.Setting{Value: "gpt-test"},
			})

			require.NoError(t, err)
			require.Equal(t, "EMOD_AI_PROVIDER=openai\nEMOD_AI_MODEL=gpt-test\n", contentOf(t, path))
		})

		t.Run("refuses a config file that the configuration refuses, and the file keeps its bytes", func(t *testing.T) {
			cases := []struct {
				name     string
				original string
				refusal  string
			}{
				{name: "a file that holds the API key", original: "EMOD_AI_API_KEY=secret-in-the-file\n", refusal: "holds EMOD_AI_API_KEY"},
				{name: "a line with no separator", original: "EMOD_AI_MODEL=old-model\nthis line has no equals sign\n", refusal: "line 2 is missing a '=' separator"},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					path := writeFile(t, tc.original)

					err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

					require.ErrorContains(t, err, tc.refusal)
					require.NotContains(t, err.Error(), "secret-in-the-file")
					require.Equal(t, tc.original, contentOf(t, path))
				})
			}
		})
	})
}

func contentOf(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}
