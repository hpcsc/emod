//go:build unit

package grounding_test

import (
	"regexp"
	"testing"

	"github.com/hpcsc/emod/examples"
	"github.com/hpcsc/emod/internal/ai/grounding"
	"github.com/hpcsc/emod/internal/cue"
	"github.com/hpcsc/emod/internal/linter"
	"github.com/stretchr/testify/require"
)

func TestGrounding(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		t.Run("holds the CUE schema of emod", func(t *testing.T) {
			require.Contains(t, grounding.Text(), cue.Schema)
		})

		t.Run("names each lint rule on one line with its description", func(t *testing.T) {
			rules := linter.Rules()
			require.Greater(t, len(rules), 1)

			text := grounding.Text()

			for _, rule := range rules {
				require.Regexp(t, `\b`+regexp.QuoteMeta(rule.Name)+`\b.*`+regexp.QuoteMeta(rule.Description), text)
			}
		})

		t.Run("holds each example model with its name, its description and its source", func(t *testing.T) {
			models := examples.All()
			require.Greater(t, len(models), 1)

			text := grounding.Text()

			for _, model := range models {
				require.Regexp(t, `\b`+regexp.QuoteMeta(model.Name)+`\b.*`+regexp.QuoteMeta(model.Description), text)
				require.Contains(t, text, model.Source)
			}
		})
	})
}
