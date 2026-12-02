//go:build unit

package desktop_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const desktopModules = "./internal/frontend/desktop/"

// vitest resolves these imports from the source tree, so only this test fails when build:desktop misses a module.
func TestFrontendAssembly(t *testing.T) {
	t.Run("build:desktop copies each module that the desktop platform imports, directly or through another module, to the folder of platform.js", func(t *testing.T) {
		steps := stepsOf(t, "build:desktop")
		platform := copyIndex(t, steps, desktopModules+"platform.desktop.js")
		assembled := steps[platform].to[:strings.LastIndex(steps[platform].to, "/")]
		cleared := clearIndex(t, steps, assembled)
		built := stepIndex(t, steps, "go build")

		imported := modulesImportedFrom(t, "platform.desktop.js")
		require.NotEmpty(t, imported, "platform.desktop.js must import a module beside it")

		for _, module := range imported {
			require.FileExists(t, repoPath(desktopModules+module))

			copied := copyIndex(t, steps, desktopModules+module)
			require.Equal(t, assembled+"/"+module, steps[copied].to,
				"build:desktop must copy "+module+" beside platform.js, where the webview resolves the import")
			require.Greater(t, copied, cleared,
				"build:desktop copies "+module+" before it clears the assembled frontend")
			require.Less(t, copied, built,
				"build:desktop copies "+module+" after the go build that embeds the frontend")
		}
	})
}

type step struct {
	command string
	from    string
	to      string
}

func stepsOf(t *testing.T, task string) []step {
	t.Helper()

	commands := capturesIn(t, taskBody(t, task), regexp.MustCompile(`(?m)^      - (.+)$`), task+" must have commands")
	copyCommand := regexp.MustCompile(`^cp (\S+) (\S+)$`)

	steps := make([]step, 0, len(commands))
	for _, command := range commands {
		s := step{command: command}
		if m := copyCommand.FindStringSubmatch(command); m != nil {
			s.from, s.to = m[1], m[2]
		}
		steps = append(steps, s)
	}

	return steps
}

func copyIndex(t *testing.T, steps []step, from string) int {
	t.Helper()

	for i, s := range steps {
		if s.from == from {
			return i
		}
	}
	require.Fail(t, "build:desktop does not copy "+from)

	return -1
}

func clearIndex(t *testing.T, steps []step, dir string) int {
	t.Helper()

	for i, s := range steps {
		cleared, ok := strings.CutPrefix(s.command, "rm -rf ")
		if ok && (dir == cleared || strings.HasPrefix(dir, cleared+"/")) {
			return i
		}
	}
	require.Fail(t, "build:desktop does not clear "+dir+" before it assembles it")

	return -1
}

func stepIndex(t *testing.T, steps []step, prefix string) int {
	t.Helper()

	for i, s := range steps {
		if strings.HasPrefix(s.command, prefix) {
			return i
		}
	}
	require.Fail(t, "build:desktop has no step that starts with "+prefix)

	return -1
}

func modulesImportedFrom(t *testing.T, module string) []string {
	t.Helper()

	relative := regexp.MustCompile(`(?:\bfrom|\bimport)\s*\(?\s*['"]\./([^'"]+)['"]`)
	seen := map[string]bool{}
	var modules []string
	pending := []string{module}
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		source, err := os.ReadFile(repoPath(desktopModules + next))
		require.NoError(t, err)
		for _, m := range relative.FindAllStringSubmatch(string(source), -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				modules = append(modules, m[1])
				pending = append(pending, m[1])
			}
		}
	}

	return modules
}
