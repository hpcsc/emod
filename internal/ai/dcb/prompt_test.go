//go:build unit

package dcb_test

import (
	"fmt"
	"os"
	"regexp"
	"slices"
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

var (
	tagTerm           = regexp.MustCompile(`\btag\([^)]*\)`)
	wellFormedTagTerm = regexp.MustCompile(`^tag\((<key>|\w+), (<field>|\w+)\)$`)
)

const shopHeader = `emod = 1

model "Shop" {
}
`

const orderingContext = `context "Ordering" {
  mode = dcb

  slice "Place Order" {
    event "OrderPlaced" {
      tags {
        order = orderId
      }

      fields {
        orderId = required(string)
      }
    }
  }
}
`

const shippingContext = `context "Shipping" {
  mode = mixed

  slice "Ship Parcel" {
    event "ParcelShipped" {
      tags {
        parcel = parcelId
      }

      fields {
        parcelId = required(string)
      }
    }
  }
}
`

const archiveContext = `context "Archive" {
  aggregate "Record" {
    slice "Archive Record" {
      event "RecordArchived" {
        fields {
          recordId = required(string)
        }
      }
    }
  }
}
`

var shopSource = shopHeader + "\n" + orderingContext + "\n" + shippingContext + "\n" + archiveContext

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

	t.Run("rules", func(t *testing.T) {
		t.Run("holds each rule of the DCB check with its description", func(t *testing.T) {
			prompt := dcb.SystemPrompt(exampleModel(t, "dcb_model"), "Fulfillment")

			var names []string
			for _, rule := range linter.Rules() {
				if isRuleOfDCBCheck(rule.Name) {
					names = append(names, rule.Name)
					require.Regexp(t, `\b`+regexp.QuoteMeta(rule.Name)+`\b.*`+regexp.QuoteMeta(rule.Description), prompt)
				}
			}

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

		t.Run("each tag term that the prompt writes has the form that the parser reads", func(t *testing.T) {
			prompt := dcb.SystemPrompt(exampleModel(t, "dcb_model"), "Fulfillment")

			terms := tagTerm.FindAllString(prompt, -1)
			require.NotEmpty(t, terms)

			var malformed []string
			for _, term := range terms {
				if !wellFormedTagTerm.MatchString(term) {
					malformed = append(malformed, term)
				}
			}
			require.Empty(t, malformed)
		})

		t.Run("holds the description of no other rule", func(t *testing.T) {
			prompt := dcb.SystemPrompt(exampleModel(t, "dcb_model"), "Fulfillment")

			for _, rule := range linter.Rules() {
				if !isRuleOfDCBCheck(rule.Name) {
					require.NotContains(t, prompt, rule.Description)
				}
			}
		})
	})

	t.Run("context", func(t *testing.T) {
		t.Run("holds each line of the context Reservations of the hotel example: its invariants, its specs and its events", func(t *testing.T) {
			source := exampleSource(t, "specs_hotel")
			start := strings.Index(source, `context "Reservations" {`)
			require.NotEqual(t, -1, start)

			prompt := dcb.SystemPrompt(exampleModel(t, "specs_hotel"), "Reservations")

			require.Empty(t, linesOnlyIn(source[start:], afterBrief(t, prompt)))
		})

		t.Run("holds the tags and the decides_on blocks of the DCB example as the example writes them", func(t *testing.T) {
			blocks := blocksIn(exampleSource(t, "dcb_model"), "tags {", "decides_on {")
			require.Len(t, blocks, 7)

			prompt := dcb.SystemPrompt(exampleModel(t, "dcb_model"), "Fulfillment")

			for _, block := range blocks {
				require.Contains(t, afterBrief(t, prompt), block)
			}
		})

		t.Run("the prompt for one context holds no line that only another context writes", func(t *testing.T) {
			prompt := dcb.SystemPrompt(parsed(t, shopSource), "Ordering")

			require.Empty(t, linesOnlyIn(shopHeader+orderingContext, prompt))
			require.Empty(t, linesIn(linesOnlyIn(shippingContext+archiveContext, orderingContext, readBrief(t)), prompt))
		})

		t.Run("an empty name holds each context in mode dcb or mixed and no line that only a context in aggregate mode writes", func(t *testing.T) {
			prompt := dcb.SystemPrompt(parsed(t, shopSource), "")

			require.Empty(t, linesOnlyIn(orderingContext+shippingContext, prompt))
			require.Empty(t, linesIn(linesOnlyIn(archiveContext, orderingContext, shippingContext, readBrief(t)), prompt))
		})

		t.Run("an empty name gives an empty prompt for a model with no context in mode dcb or mixed", func(t *testing.T) {
			prompt := dcb.SystemPrompt(exampleModel(t, "specs_hotel"), "")

			require.Empty(t, prompt)
		})

		t.Run("a name that the model does not declare gives the brief and the rules, and no line of a context", func(t *testing.T) {
			prompt := dcb.SystemPrompt(parsed(t, shopSource), "Billing")

			require.Contains(t, prompt, readBrief(t))
			for _, rule := range linter.Rules() {
				if isRuleOfDCBCheck(rule.Name) {
					require.Contains(t, prompt, rule.Description)
				}
			}
			require.Empty(t, linesIn(linesOnlyIn(shopSource, readBrief(t)), prompt))
		})
	})
}

func isRuleOfDCBCheck(name string) bool {
	switch name {
	case "dcb-in-aggregate-mode", "aggregate-in-dcb-mode", "spec/given-outside-boundary":
		return true
	}
	return strings.HasPrefix(name, "dcb/")
}

func afterBrief(t *testing.T, prompt string) string {
	t.Helper()

	brief := readBrief(t)
	start := strings.Index(prompt, brief)
	require.NotEqual(t, -1, start, "the prompt holds the brief")

	return prompt[start+len(brief):]
}

func linesOf(text string) []string {
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

func linesOnlyIn(text string, others ...string) []string {
	known := map[string]bool{}
	for _, other := range others {
		for _, line := range linesOf(other) {
			known[line] = true
		}
	}

	var only []string
	for _, line := range linesOf(text) {
		if !known[line] {
			only = append(only, line)
		}
	}
	return only
}

func linesIn(lines []string, text string) []string {
	present := map[string]bool{}
	for _, line := range linesOf(text) {
		present[line] = true
	}

	var found []string
	for _, line := range lines {
		if present[line] {
			found = append(found, line)
		}
	}
	return found
}

func blocksIn(source string, openings ...string) []string {
	lines := linesOf(source)

	var blocks []string
	for start, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !slices.Contains(openings, trimmed) {
			continue
		}
		closing := strings.Repeat(" ", len(line)-len(strings.TrimLeft(line, " "))) + "}"
		end := start + 1
		for end < len(lines) && lines[end] != closing {
			end++
		}
		blocks = append(blocks, strings.Join(lines[start:end+1], "\n"))
	}
	return blocks
}

func parsed(t *testing.T, source string) *ast.Model {
	t.Helper()

	model, diagnostics := oracle.Parse(source, "shop.emod")
	require.Empty(t, diagnostics)

	return model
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
