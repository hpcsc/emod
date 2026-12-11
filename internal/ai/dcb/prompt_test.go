//go:build unit

package dcb_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hpcsc/emod/examples"
	"github.com/hpcsc/emod/internal/ai/dcb"
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/linter"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/stretchr/testify/require"
)

const (
	markdownFence = "```"
	emodFence     = markdownFence + "emod"
)

var briefRuleName = regexp.MustCompile("\\(rule\\s+`([^`]+)`\\)")

func TestSystemPrompt(t *testing.T) {
	t.Run("brief", func(t *testing.T) {
		t.Run("the prompt holds the whole of brief.md", func(t *testing.T) {
			brief := readBrief(t)

			prompt := dcb.SystemPrompt(exampleModel(t, "dcb_model"), "Fulfillment")

			require.Contains(t, prompt, brief)
		})

		t.Run("each rule that the brief names is a rule of the check", func(t *testing.T) {
			require.Empty(t, unknownRuleNames(readBrief(t)))
		})

		t.Run("names each rule of the DCB check", func(t *testing.T) {
			names := ruleNamesIn(readBrief(t))

			require.Subset(t, names, []string{
				"dcb/untagged-event",
				"dcb/query-too-broad",
				"dcb/single-tag-everywhere",
				"dcb/orphan-tag-key",
				"dcb-in-aggregate-mode",
				"aggregate-in-dcb-mode",
				"spec/given-outside-boundary",
			})
		})

		t.Run("a copy with a misspelled rule name fails the rule check, which names the misspelled name", func(t *testing.T) {
			brief := readBrief(t)
			misspelled := strings.Replace(brief, "(rule `dcb/orphan-tag-key`)", "(rule `dcb/orphan-tag-keys`)", 1)
			require.NotEqual(t, brief, misspelled)

			require.Equal(t, []string{"dcb/orphan-tag-keys"}, unknownRuleNames(misspelled))
		})

		t.Run("each fenced emod block passes the check with no diagnostic", func(t *testing.T) {
			blocks := emodBlocksIn(readBrief(t))
			require.NotEmpty(t, blocks)

			for _, block := range blocks {
				diagnostics := oracle.Check(block.source, fmt.Sprintf("brief.md:%d", block.line))

				require.Empty(t, diagnostics)
			}
		})

		t.Run("a fenced emod block is cut from the DCB example model", func(t *testing.T) {
			exampleLines := map[string]bool{}
			for _, line := range strings.Split(exampleSource(t, "dcb_model"), "\n") {
				exampleLines[line] = true
			}

			var cuts []int
			for _, block := range emodBlocksIn(readBrief(t)) {
				cut := true
				for _, line := range strings.Split(strings.TrimSuffix(block.source, "\n"), "\n") {
					cut = cut && exampleLines[line]
				}
				if cut {
					cuts = append(cuts, block.line)
				}
			}

			require.NotEmpty(t, cuts)
		})

		t.Run("each fenced emod block is what emod fmt prints for it", func(t *testing.T) {
			blocks := emodBlocksIn(readBrief(t))
			require.NotEmpty(t, blocks)

			for _, block := range blocks {
				model, diagnostics := oracle.Parse(block.source, fmt.Sprintf("brief.md:%d", block.line))
				require.Empty(t, diagnostics)

				require.Equal(t, formatter.Format(model), block.source)
			}
		})
	})
}

func readBrief(t *testing.T) string {
	t.Helper()

	text, err := os.ReadFile("brief.md")
	require.NoError(t, err)

	return string(text)
}

func ruleNamesIn(text string) []string {
	var names []string
	for _, match := range briefRuleName.FindAllStringSubmatch(text, -1) {
		names = append(names, match[1])
	}
	return names
}

func unknownRuleNames(text string) []string {
	var unknown []string
	for _, name := range ruleNamesIn(text) {
		if _, err := linter.RuleDescription(name); err != nil {
			unknown = append(unknown, name)
		}
	}
	return unknown
}

type emodBlock struct {
	line   int
	source string
}

func emodBlocksIn(text string) []emodBlock {
	lines := strings.Split(text, "\n")

	var blocks []emodBlock
	for opening := 0; opening < len(lines); opening++ {
		if strings.TrimSpace(lines[opening]) != emodFence {
			continue
		}

		closing := opening + 1
		for closing < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[closing]), markdownFence) {
			closing++
		}

		blocks = append(blocks, emodBlock{
			line:   opening + 1,
			source: strings.Join(lines[opening+1:closing], "\n") + "\n",
		})
		opening = closing
	}

	return blocks
}

func exampleSource(t *testing.T, name string) string {
	t.Helper()

	for _, example := range examples.All() {
		if example.Name == name {
			return example.Source
		}
	}
	require.FailNow(t, "no example model named "+name)
	return ""
}

func exampleModel(t *testing.T, name string) *ast.Model {
	t.Helper()

	model, diagnostics := oracle.Parse(exampleSource(t, name), name+".emod")
	require.Empty(t, diagnostics)

	return model
}
