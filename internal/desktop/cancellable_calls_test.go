//go:build unit

package desktop_test

import (
	"os"
	"regexp"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
)

// Wails cancels the context of a bound method that takes context.Context first
// only when the page cancels the promise of its binding call.
func TestCancellableCalls(t *testing.T) {
	t.Run("methods", func(t *testing.T) {
		t.Run("finds Ask, CheckSettings, Edit, GenerateDraft, GenerateQuestions and Review among the methods of AIService that take context.Context first", func(t *testing.T) {
			require.Subset(t, cancellableMethodsOf(t, "AIService"), []string{"Ask", "CheckSettings", "Edit", "GenerateDraft", "GenerateQuestions", "Review"})
		})
	})

	t.Run("calls", func(t *testing.T) {
		for _, receiver := range servicesRegisteredBy(t, "../../cmd/emod-desktop/main.go") {
			for _, method := range cancellableMethodsOf(t, receiver) {
				binding := receiver + "." + method
				t.Run("platform.desktop.js calls "+binding+" only through cancelOnAbort", func(t *testing.T) {
					require.Zero(t, callsOutsideCancelOnAbort(t, "../frontend/desktop/platform.desktop.js", binding),
						"platform.desktop.js calls %s other than through cancelOnAbort, so a Cancel in the page leaves its request running", binding)
				})
			}
		}
	})
}

func cancellableMethodsOf(t *testing.T, receiver string) []string {
	t.Helper()

	pattern := regexp.MustCompile(`func \(\w+ \*` + receiver + `\) ([A-Z]\w*)\(\s*(?:\w+\s+)?context\.Context\b`)
	var methods []string
	for _, path := range packageSourceFiles(t) {
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		for _, m := range pattern.FindAllStringSubmatch(string(raw), -1) {
			methods = append(methods, m[1])
		}
	}
	sort.Strings(methods)

	return methods
}

func callsOutsideCancelOnAbort(t *testing.T, path, binding string) int {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	outside := 0
	for _, m := range regexp.MustCompile(`(cancelOnAbort\(\s*)?\b`+regexp.QuoteMeta(binding)+`\(`).FindAllStringSubmatch(string(raw), -1) {
		if m[1] == "" {
			outside++
		}
	}

	return outside
}
