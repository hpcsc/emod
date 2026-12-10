//go:build unit

package textdiff_test

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/textdiff"
	"github.com/stretchr/testify/require"
)

func text(lines ...string) string {
	var builder strings.Builder
	for _, line := range lines {
		builder.WriteString(line + "\n")
	}
	return builder.String()
}

func longestCommonLength(a, b []string) int {
	lengths := make([][]int, len(a)+1)
	for i := range lengths {
		lengths[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lengths[i][j] = lengths[i+1][j+1] + 1
			} else {
				lengths[i][j] = max(lengths[i+1][j], lengths[i][j+1])
			}
		}
	}
	return lengths[0][0]
}

func randomLines(random *rand.Rand) []string {
	lines := make([]string, random.IntN(12))
	for i := range lines {
		lines[i] = string(rune('a' + random.IntN(4)))
	}
	return lines
}

func TestUnified(t *testing.T) {
	t.Run("hunks", func(t *testing.T) {
		t.Run("a line added in the middle of a text has three lines of context on each side", func(t *testing.T) {
			before := text("1", "2", "3", "4", "5", "6", "7", "8", "9", "10")
			after := text("1", "2", "3", "4", "5", "new", "6", "7", "8", "9", "10")

			require.Equal(t, "@@ -3,6 +3,7 @@\n 3\n 4\n 5\n+new\n 6\n 7\n 8\n", textdiff.Unified(before, after))
		})

		t.Run("changes with seven unchanged lines between them are two hunks", func(t *testing.T) {
			before := text("1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15")
			after := text("1", "2", "3", "new", "4", "5", "6", "7", "8", "9", "10", "eleven", "12", "13", "14", "15")

			require.Equal(t,
				"@@ -1,6 +1,7 @@\n 1\n 2\n 3\n+new\n 4\n 5\n 6\n"+
					"@@ -8,7 +9,7 @@\n 8\n 9\n 10\n-11\n+eleven\n 12\n 13\n 14\n",
				textdiff.Unified(before, after))
		})

		t.Run("changes with six unchanged lines between them share one hunk", func(t *testing.T) {
			before := text("1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15")
			after := text("1", "2", "three", "4", "5", "6", "7", "8", "9", "ten", "11", "12", "13", "14", "15")

			require.Equal(t,
				"@@ -1,13 +1,13 @@\n 1\n 2\n-3\n+three\n 4\n 5\n 6\n 7\n 8\n 9\n-10\n+ten\n 11\n 12\n 13\n",
				textdiff.Unified(before, after))
		})

		t.Run("changes in the first and the last line have only the context that exists", func(t *testing.T) {
			before := text("1", "2", "3", "4", "5", "6", "7", "8", "9", "10")
			after := text("one", "2", "3", "4", "5", "6", "7", "8", "9", "ten")

			require.Equal(t,
				"@@ -1,4 +1,4 @@\n-1\n+one\n 2\n 3\n 4\n"+
					"@@ -7,4 +7,4 @@\n 7\n 8\n 9\n-10\n+ten\n",
				textdiff.Unified(before, after))
		})
	})

	t.Run("lines", func(t *testing.T) {
		t.Run("a replaced line is a removed line and an added line", func(t *testing.T) {
			require.Equal(t, "@@ -1,3 +1,3 @@\n a\n-b\n+B\n c\n", textdiff.Unified(text("a", "b", "c"), text("a", "B", "c")))
		})

		t.Run("a removed line starts with a minus", func(t *testing.T) {
			require.Equal(t, "@@ -1,3 +1,2 @@\n a\n-b\n c\n", textdiff.Unified(text("a", "b", "c"), text("a", "c")))
		})

		t.Run("a line that both texts keep between two changes is context", func(t *testing.T) {
			require.Equal(t,
				"@@ -1,5 +1,5 @@\n a\n-b\n+X\n c\n-d\n+Y\n e\n",
				textdiff.Unified(text("a", "b", "c", "d", "e"), text("a", "X", "c", "Y", "e")))
		})

		t.Run("lines that both texts keep in the same order are context when another line moves past them", func(t *testing.T) {
			require.Equal(t,
				"@@ -1,3 +1,3 @@\n-a\n b\n c\n+a\n",
				textdiff.Unified(text("a", "b", "c"), text("b", "c", "a")))
		})

		t.Run("removes and adds only the lines outside a longest common subsequence of the two texts", func(t *testing.T) {
			random := rand.New(rand.NewPCG(4, 2))
			for range 500 {
				before, after := randomLines(random), randomLines(random)
				removedLines, addedLines := 0, 0
				for _, diffLine := range strings.Split(textdiff.Unified(text(before...), text(after...)), "\n") {
					switch {
					case strings.HasPrefix(diffLine, "-"):
						removedLines++
					case strings.HasPrefix(diffLine, "+"):
						addedLines++
					}
				}

				common := longestCommonLength(before, after)
				require.Equal(t, len(before)-common, removedLines, "before %q, after %q", before, after)
				require.Equal(t, len(after)-common, addedLines, "before %q, after %q", before, after)
			}
		})
	})

	t.Run("texts", func(t *testing.T) {
		t.Run("equal texts have an empty diff", func(t *testing.T) {
			require.Empty(t, textdiff.Unified(text("a", "b"), text("a", "b")))
		})

		t.Run("each line of the text after an empty text is added", func(t *testing.T) {
			require.Equal(t, "@@ -0,0 +1,2 @@\n+a\n+b\n", textdiff.Unified("", text("a", "b")))
		})

		t.Run("each line of the text before an empty text is removed", func(t *testing.T) {
			require.Equal(t, "@@ -1,2 +0,0 @@\n-a\n-b\n", textdiff.Unified(text("a", "b"), ""))
		})

		t.Run("a last line with no newline is marked", func(t *testing.T) {
			require.Equal(t,
				"@@ -1,2 +1,2 @@\n a\n-b\n\\ No newline at end of file\n+b\n",
				textdiff.Unified("a\nb", text("a", "b")))
		})
	})
}
