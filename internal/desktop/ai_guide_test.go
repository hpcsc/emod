//go:build unit

package desktop_test

import (
	"os"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/linter"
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

	t.Run("quotes Cancel and the line of a stopped call in the section on a change by instruction, as the AI panel writes them", func(t *testing.T) {
		section := sectionOf(t, wordsOf(t, "../../site/content/docs/ai.md"), "## Change the model with an instruction", "### Undo an accepted change")
		chat := wordsOf(t, "../frontend/desktop/ai-chat.js")

		for _, label := range []string{"Cancel", "The call stopped. The model did not change."} {
			require.True(t, strings.Contains(chat, label), "the AI panel no longer shows %q, a label that the AI guide quotes", label)
			require.True(t, strings.Contains(section, label), "the section on a change by instruction does not quote %q, a label that the AI panel shows", label)
		}
	})

	t.Run("says in the section on a change by instruction that Escape in the AI panel stops the call that runs", func(t *testing.T) {
		section := sectionOf(t, wordsOf(t, "../../site/content/docs/ai.md"), "## Change the model with an instruction", "### Undo an accepted change")

		require.True(t, strings.Contains(section, "Escape in the AI panel stops the call"),
			"the section on a change by instruction must say that Escape in the AI panel stops the call that runs")
	})

	t.Run("quotes Cancel and the line of a stopped check in the section on the settings dialog, as the dialog writes them", func(t *testing.T) {
		section := sectionOf(t, wordsOf(t, "../../site/content/docs/ai.md"), "## Set up AI in the desktop app", "### The API key field")
		dialog := wordsOf(t, "../frontend/desktop/ai-settings.js")

		for _, label := range []string{"Cancel", "The check stopped."} {
			require.True(t, strings.Contains(dialog, label), "the settings dialog no longer shows %q, a label that the AI guide quotes", label)
			require.True(t, strings.Contains(section, label), "the section on the settings dialog does not quote %q, a label that the dialog shows", label)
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

	t.Run("quotes Convert to DCB in the section on a conversion, as the AI panel writes it", func(t *testing.T) {
		section := sectionOf(t, wordsOf(t, "../../site/content/docs/ai.md"), "### Convert a context to DCB", "## Ask a question about the model")
		panel := wordsOf(t, "../frontend/desktop/ai-panel.js")

		require.True(t, strings.Contains(panel, "'Convert to DCB'"), "the AI panel no longer shows 'Convert to DCB', a label that the AI guide quotes")
		require.True(t, strings.Contains(section, "**Convert to DCB**"), "the section on a conversion does not quote **Convert to DCB**, a label that the AI panel shows")
	})

	t.Run("names in the section on a conversion the mode rules of the check, as the linter names them", func(t *testing.T) {
		section := sectionOf(t, wordsOf(t, "../../site/content/docs/ai.md"), "### Convert a context to DCB", "## Ask a question about the model")

		for _, rule := range []string{"dcb-in-aggregate-mode", "aggregate-in-dcb-mode"} {
			_, err := linter.RuleDescription(rule)
			require.NoError(t, err, "the linter no longer has the rule %s, which the AI guide names", rule)
			require.True(t, strings.Contains(section, "`"+rule+"`"), "the section on a conversion does not name the rule %s", rule)
		}
	})

	t.Run("says what a conversion to DCB sends to the host", func(t *testing.T) {
		_, leaves, found := strings.Cut(wordsOf(t, "../../site/content/docs/ai.md"), "## Data that leaves your machine")
		require.True(t, found, "the AI guide must have the section on the data that leaves your machine")

		require.True(t, strings.Contains(leaves, "A [conversion to DCB](#convert-a-context-to-dcb) sends what a change by instruction sends, "+
			"and its prompt also holds the DCB brief and the rules of the DCB check"),
			"the section on the data that leaves your machine must say what a conversion to DCB sends")
	})

	t.Run("quotes each label of a question in the section on a question, as the chat writes it", func(t *testing.T) {
		section := sectionOf(t, wordsOf(t, "../../site/content/docs/ai.md"), "## Ask a question about the model", "## Data that leaves your machine")
		chat := wordsOf(t, "../frontend/desktop/ai-chat.js")

		for _, label := range []struct {
			inChat  string
			inGuide string
		}{
			{inChat: "'Change'", inGuide: "**Change**"},
			{inChat: "'Ask'", inGuide: "**Ask**"},
			{inChat: "'Answer'", inGuide: "**Answer**"},
			{inChat: "The model gave no answer.", inGuide: "`The model gave no answer.`"},
			{inChat: "'The diagram cannot select '", inGuide: "`The diagram cannot select "},
			{inChat: "' (not in the model)'", inGuide: "`(not in the model)`"},
			{inChat: "'Cancel'", inGuide: "**Cancel**"},
			{inChat: "The call stopped. The model did not change.", inGuide: "`The call stopped. The model did not change.`"},
		} {
			require.True(t, strings.Contains(chat, label.inChat), "the AI panel no longer shows %s, a label that the AI guide quotes", label.inChat)
			require.True(t, strings.Contains(section, label.inGuide), "the section on a question does not quote %s, a label that the AI panel shows", label.inGuide)
		}
	})

	t.Run("says in the section on a question that Escape in the AI panel stops a question, and that a question never changes the text of the model", func(t *testing.T) {
		section := sectionOf(t, wordsOf(t, "../../site/content/docs/ai.md"), "## Ask a question about the model", "## Data that leaves your machine")

		require.True(t, strings.Contains(section, "Escape in the AI panel stop a question"),
			"the section on a question must say that Cancel and Escape in the AI panel stop a question")
		require.True(t, strings.Contains(section, "A question never changes the text of the model."),
			"the section on a question must say that a question never changes the text of the model")
	})

	t.Run("says what a question sends to the host", func(t *testing.T) {
		_, leaves, found := strings.Cut(wordsOf(t, "../../site/content/docs/ai.md"), "## Data that leaves your machine")
		require.True(t, found, "the AI guide must have the section on the data that leaves your machine")

		require.True(t, strings.Contains(leaves, "question](#ask-a-question-about-the-model) sends the model source, its JSON export with the diagnostics of the checks, "+
			"the facts of the exact queries for each name that the question holds, and the question to the host that the header of the AI panel names"),
			"the section on the data that leaves your machine must say what a question sends")
	})

	t.Run("names AI ▸ Undo AI Change as the AI menu writes it, and says that Undo never writes the file", func(t *testing.T) {
		guide := wordsOf(t, "../../site/content/docs/ai.md")
		menu := wordsOf(t, "../../cmd/emod-desktop/ai_menu.go")

		require.True(t, strings.Contains(menu, `NewMenuItem("Undo AI Change")`), "the AI menu no longer has the item Undo AI Change, which the AI guide names")
		require.True(t, strings.Contains(guide, "**AI ▸ Undo AI Change**"), "the AI guide does not name AI ▸ Undo AI Change, an item of the AI menu")
		require.True(t, strings.Contains(guide, "Undo never writes the file: **File ▸ Save** writes it"),
			"the AI guide must say that File ▸ Save writes the file and Undo never does")
	})
}

func sectionOf(t *testing.T, guide, heading, nextHeading string) string {
	t.Helper()

	_, after, found := strings.Cut(guide, heading)
	require.True(t, found, "the AI guide must have the section %q", heading)
	section, _, found := strings.Cut(after, nextHeading)
	require.True(t, found, "the AI guide must have %q after %q", nextHeading, heading)

	return section
}

func wordsOf(t *testing.T, path string) string {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	return strings.Join(strings.Fields(string(raw)), " ")
}
