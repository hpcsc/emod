//go:build unit

package desktop_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAIGuide(t *testing.T) {
	t.Run("quotes each label of a change by instruction as the AI panel writes it", func(t *testing.T) {
		guide := wordsOf(t, "../../site/content/docs/ai.md")
		chat := wordsOf(t, "../frontend/desktop/ai-chat.js")
		panel := wordsOf(t, "../frontend/desktop/ai-panel.js")

		for _, label := range []struct {
			text   string
			source string
		}{
			{text: "Cmd-Enter or Ctrl-Enter", source: chat},
			{text: "Focus: ", source: chat},
			{text: "(outside the focus)", source: chat},
			{text: "passes the check", source: chat},
			{text: "Passes the check.", source: chat},
			{text: "New findings:", source: chat},
			{text: "Accept with", source: chat},
			{text: "Try Again", source: chat},
			{text: "Reject", source: chat},
			{text: "Run again on the current text", source: chat},
			{text: "This session: ", source: panel},
		} {
			require.True(t, strings.Contains(label.source, label.text), "the AI panel no longer shows %q, a label that the AI guide quotes", label.text)
			require.True(t, strings.Contains(guide, label.text), "the AI guide does not quote %q, a label that the AI panel shows", label.text)
		}
	})

	t.Run("says that the AI never writes the file, and what a change by instruction sends to the host", func(t *testing.T) {
		guide := wordsOf(t, "../../site/content/docs/ai.md")
		_, leaves, found := strings.Cut(guide, "## Data that leaves your machine")
		require.True(t, found, "the AI guide must have the section on the data that leaves your machine")

		require.True(t, strings.Contains(guide, "The AI never writes the file: **File ▸ Save** writes it"),
			"the AI guide must say that File ▸ Save writes the file and the AI never does")
		require.True(t, strings.Contains(leaves, "change by instruction](#change-the-model-with-an-instruction) sends the model source, its JSON export"),
			"the section on the data that leaves your machine must say what a change by instruction sends")
	})
}

func wordsOf(t *testing.T, path string) string {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	return strings.Join(strings.Fields(string(raw)), " ")
}
