//go:build unit

package config_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

		t.Run("creates no file when it refuses a value", func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "emod", "config")

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: " spaced-model"}})

			require.ErrorContains(t, err, "the config file cannot hold a value with spaces around it")
			require.NoFileExists(t, path)
		})

		t.Run("keeps the bytes of the file and leaves no working file beside it when the rename fails", func(t *testing.T) {
			original := "# settings\nEMOD_AI_MODEL=old-model\n"
			path := writeFile(t, original)
			denyDelete(t, path)

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.ErrorContains(t, err, "writing config file "+path)
			require.Equal(t, original, contentOf(t, path))
			require.Equal(t, []string{filepath.Base(path)}, namesIn(t, filepath.Dir(path)))
		})

		t.Run("refuses a cycle of links, and writes nothing", func(t *testing.T) {
			chdirToScratch(t)
			dir := t.TempDir()
			path := filepath.Join(dir, "config")
			require.NoError(t, os.Symlink("other", path))
			require.NoError(t, os.Symlink("config", filepath.Join(dir, "other")))

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.EqualError(t, err, "config file "+path+": too many levels of symbolic links")
			require.Equal(t, []string{"config", "other"}, namesIn(t, dir))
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

	t.Run("links", func(t *testing.T) {
		t.Run("writes the file that a link names, and the link stays a link", func(t *testing.T) {
			chdirToScratch(t)
			dir := t.TempDir()
			named := filepath.Join(dir, "dotfiles", "emod-config")
			require.NoError(t, os.MkdirAll(filepath.Dir(named), 0o700))
			require.NoError(t, os.WriteFile(named, []byte("# from the dotfiles\nEMOD_AI_MODEL=old-model\n"), 0o600))
			path := filepath.Join(dir, "home", "config")
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.Symlink("../dotfiles/emod-config", path))

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.NoError(t, err)
			require.Equal(t, "../dotfiles/emod-config", linkOf(t, path))
			require.Equal(t, "# from the dotfiles\nEMOD_AI_MODEL=new-model\n", contentOf(t, named))
		})

		t.Run("writes the file at the end of a link to a link, each relative to its own folder", func(t *testing.T) {
			chdirToScratch(t)
			dir := t.TempDir()
			for _, folder := range []string{"home", "links/deep", "dotfiles"} {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, folder), 0o700))
			}
			named := filepath.Join(dir, "dotfiles", "emod-config")
			require.NoError(t, os.WriteFile(named, []byte("EMOD_AI_MODEL=old-model\n"), 0o600))
			middle := filepath.Join(dir, "links", "deep", "middle")
			require.NoError(t, os.Symlink("../../dotfiles/emod-config", middle))
			path := filepath.Join(dir, "home", "config")
			require.NoError(t, os.Symlink("../links/deep/middle", path))

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.NoError(t, err)
			require.Equal(t, "../links/deep/middle", linkOf(t, path))
			require.Equal(t, "../../dotfiles/emod-config", linkOf(t, middle))
			require.Equal(t, "EMOD_AI_MODEL=new-model\n", contentOf(t, named))
			require.Equal(t, []string{"dotfiles", "home", "links"}, namesIn(t, dir))
		})

		t.Run("resolves a relative link against the folder that holds it when a folder above it is a link", func(t *testing.T) {
			chdirToScratch(t)
			dir := t.TempDir()
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "real", "home"), 0o700))
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "real", "dotfiles"), 0o700))
			named := filepath.Join(dir, "real", "dotfiles", "emod-config")
			require.NoError(t, os.WriteFile(named, []byte("EMOD_AI_MODEL=old-model\n"), 0o600))
			require.NoError(t, os.Symlink("../dotfiles/emod-config", filepath.Join(dir, "real", "home", "config")))
			require.NoError(t, os.Symlink(filepath.Join(dir, "real", "home"), filepath.Join(dir, "home")))
			path := filepath.Join(dir, "home", "config")

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.NoError(t, err)
			require.Equal(t, "EMOD_AI_MODEL=new-model\n", contentOf(t, named))
			require.NoFileExists(t, filepath.Join(dir, "dotfiles", "emod-config"))
		})

		t.Run("creates the file that a link names when it does not exist", func(t *testing.T) {
			chdirToScratch(t)
			dir := t.TempDir()
			path := filepath.Join(dir, "config")
			require.NoError(t, os.Symlink("emod-config", path))

			err := config.WriteSettings(path, config.Settings{Model: config.Setting{Value: "new-model"}})

			require.NoError(t, err)
			require.Equal(t, "emod-config", linkOf(t, path))
			require.Equal(t, "EMOD_AI_MODEL=new-model\n", contentOf(t, filepath.Join(dir, "emod-config")))
		})
	})
}

func contentOf(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func linkOf(t *testing.T, path string) string {
	t.Helper()
	link, err := os.Readlink(path)
	require.NoError(t, err)
	return link
}

func namesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// A rename over a file needs permission to delete it, and only a darwin ACL
// denies that while the folder still lets a working file be created and removed.
// /bin/chmod by absolute path: a GNU chmod earlier on PATH does not understand +a.
func denyDelete(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("denying delete on its own needs a darwin ACL")
	}
	require.NoError(t, exec.Command("/bin/chmod", "+a", os.Getenv("USER")+" deny delete", path).Run())
	t.Cleanup(func() { exec.Command("/bin/chmod", "-N", path).Run() })
}

// A link that the code resolves against the current directory then writes into
// a scratch folder, and not into the package folder.
func chdirToScratch(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
}
