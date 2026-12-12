//go:build unit

package generate_test

import (
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/hpcsc/emod/internal/ai/generate"
	"github.com/hpcsc/emod/internal/ai/grounding"
	"github.com/hpcsc/emod/internal/cue"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/linter"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/stretchr/testify/require"
)

const draftFilename = "generated.emod"

const inboundEmail = `emod = 1

# Draft by emod ai generate. Check each assumption with the domain expert.
# Assumption 1: The mail provider sends each email to the system as an external event.
# Assumption 2: Nobody checks a classification before the system acts on it.
model "Inbound Customer Email" {
}

context "InboundEmail" {
  aggregate "Email" {
    slice "Receive Email" {
      description = "A customer email arrives from the mail provider"

      event "EmailReceived" {
        source = external("Mail Provider")

        fields {
          emailId = required(string)
          sender  = required(string)
        }
      }
    }

    slice "Emails to Classify" {
      description = "The system classifies each email that arrives"

      view "UnclassifiedEmailsView" {
        subscribes = [EmailReceived, EmailClassified]

        fields {
          emailId = required(string)
        }
      }

      automation "EmailClassifier" {
        on      = EmailReceived
        reads   = UnclassifiedEmailsView
        command = ClassifyEmail
      }
    }

    # Rule: an email gets exactly one classification.
    slice "Classify Email" {
      description = "The system records if an email is a question or a complaint"

      command "ClassifyEmail" {
        fields {
          emailId  = required(string)
          category = required(string)
        }
      }

      event "EmailClassified" {
        fields {
          emailId    = required(string)
          category   = required(string)
          confidence = required(decimal)
        }
      }

      flow = <<-FLOW
        command -> event:    ClassifyEmail -> EmailClassified
      FLOW
    }

    slice "Complaints to Escalate" {
      description = "The system opens a case for each complaint"

      view "ComplaintsToEscalateView" {
        subscribes = [EmailClassified, SupportCaseOpened]

        fields {
          emailId = required(string)
        }
      }

      automation "CaseOpener" {
        on      = EmailClassified
        reads   = ComplaintsToEscalateView
        command = OpenSupportCase

        target {
          context = SupportCases
        }
      }
    }
  }
}

context "SupportCases" {
  aggregate "SupportCase" {
    slice "Open Support Case" {
      description = "A complaint becomes a case for a support agent"

      command "OpenSupportCase" {
        fields {
          emailId = required(string)
          sender  = required(string)
        }
      }

      event "SupportCaseOpened" {
        fields {
          caseId  = required(string)
          emailId = required(string)
          sender  = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    OpenSupportCase -> SupportCaseOpened
      FLOW
    }
  }
}
`

var (
	inboundAssumptions = []string{
		"The mail provider sends each email to the system as an external event.",
		"Nobody checks a classification before the system acts on it.",
	}
	inboundRules = []generate.Rule{{Slice: "Classify Email", Text: "an email gets exactly one classification."}}
)

const library = `emod = 1

# Assumption 1: A member borrows each copy at the desk.
model "Library" {
}

context "Catalogue" {
  aggregate "Title" {
    slice "Add Title" {
      command "AddTitle" {
        fields {
          titleId = required(string)
        }
      }

      event "TitleAdded" {
        fields {
          titleId = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    AddTitle -> TitleAdded
      FLOW
    }

    # A librarian reads this list.
    # Rule: a title has one entry in the catalogue.
    slice "List Titles" {
      view "TitlesView" {
        subscribes = [TitleAdded]
      }
    }
  }
}

context "Lending" {
  mode = dcb

  # Rule: a member holds at most five copies at one time.
  slice "Borrow a Copy" {
    command "BorrowCopy" {
      fields {
        copyId = required(string)
      }
    }

    event "CopyBorrowed" {
      tags {
        copy = copyId
      }

      fields {
        copyId = required(string)
      }
    }

    flow = <<-FLOW
      command -> event:    BorrowCopy -> CopyBorrowed
    FLOW
  }
}
`

func inboundEmailWithNoReads(t *testing.T) string {
	t.Helper()
	return replaced(t, inboundEmail, "        reads   = ComplaintsToEscalateView\n", "")
}

func inboundEmailWithSpec(t *testing.T) string {
	t.Helper()
	return replaced(t, inboundEmail, `        command -> event:    ClassifyEmail -> EmailClassified
      FLOW
`, `        command -> event:    ClassifyEmail -> EmailClassified
      FLOW

      spec "classifies an email that arrives" {
        given = [EmailReceived({ emailId = "E-1" })]
        when  = ClassifyEmail({ emailId = "E-1" })
        then  = [EmailClassified({ emailId = "E-1" })]
      }
`)
}

func replaced(t *testing.T, source, old, new string) string {
	t.Helper()
	require.Contains(t, source, old)
	return strings.Replace(source, old, new, 1)
}

func fenced(source string) string {
	return "```emod\n" + source + "```\n"
}

func checked(t *testing.T, source string, rules ...string) []*diagnostic.Entry {
	t.Helper()
	diagnostics := oracle.Check(source, draftFilename)
	var names []string
	for _, entry := range diagnostics {
		names = append(names, entry.RuleName)
	}
	require.ElementsMatch(t, rules, names)
	return diagnostics
}

func classifyEmail() generate.DraftRequest {
	return generate.DraftRequest{Description: description}
}

func workedQuestions() []generate.Question {
	return []generate.Question{
		{Number: 1, Topic: "external-systems", Text: "How does an email reach the system?", Choices: []generate.Choice{
			{Letter: "A", Text: "The mail provider sends each email to the system"},
			{Letter: "B", Text: "A person forwards each email"},
		}},
		{Number: 2, Topic: "order", Text: "Does a person check a classification before the system acts on it?", Choices: []generate.Choice{
			{Letter: "A", Text: "Yes, an agent approves each one"},
			{Letter: "B", Text: "No, the system acts at once"},
		}},
		{Number: 3, Topic: "boundaries", Text: "Who works a support case after it opens?", Choices: []generate.Choice{
			{Letter: "A", Text: "The case system of the support team, outside this model"},
			{Letter: "B", Text: "This model, with its own slices for the agent"},
		}},
		{Number: 4, Topic: "failures", Text: "Can one email get two classifications?", Choices: []generate.Choice{
			{Letter: "A", Text: "No, an email gets exactly one classification"},
			{Letter: "B", Text: "Yes, a later classification replaces the earlier one"},
		}},
	}
}

func withAnswers(answers ...generate.Answer) generate.DraftRequest {
	return generate.DraftRequest{Description: description, Questions: workedQuestions(), Answers: answers}
}

func turnOf(t *testing.T, request generate.DraftRequest) string {
	t.Helper()
	model := llm.NewFake(answer(fenced(inboundEmail), 1, 1))
	_, err := generate.DraftModel(context.Background(), model, request)
	require.NoError(t, err)
	require.Len(t, model.Requests(), 1)
	return model.Requests()[0].Messages[0].Content
}

var summaryRuleName = regexp.MustCompile("\\(rule `([^`]+)`\\)")

func systemOf(t *testing.T) string {
	t.Helper()
	model := llm.NewFake(answer(fenced(inboundEmail), 1, 1))
	_, err := generate.DraftModel(context.Background(), model, classifyEmail())
	require.NoError(t, err)
	require.Len(t, model.Requests(), 1)
	return model.Requests()[0].System
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(text)
}

func emodBlocksIn(text string) []string {
	var blocks []string
	lines := strings.Split(text, "\n")
	for opening := 0; opening < len(lines); opening++ {
		if lines[opening] != "```emod" {
			continue
		}
		closing := opening + 1
		for closing < len(lines) && lines[closing] != "```" {
			closing++
		}
		blocks = append(blocks, strings.Join(lines[opening+1:closing], "\n")+"\n")
		opening = closing
	}
	return blocks
}

func paragraphOf(t *testing.T, text, holding string) string {
	t.Helper()
	for _, paragraph := range strings.Split(text, "\n\n") {
		if strings.Contains(paragraph, holding) {
			return strings.Trim(paragraph, "\n")
		}
	}
	require.FailNow(t, "no paragraph holds the text", holding)
	return ""
}

func TestDraftModel(t *testing.T) {
	t.Run("request", func(t *testing.T) {
		t.Run("each request holds the description as the one user turn before the feedback, and a system prompt without it", func(t *testing.T) {
			model := llm.NewFake(answer(fenced(inboundEmailWithNoReads(t)), 1, 1), answer(fenced(inboundEmail), 1, 1))

			_, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.Len(t, model.Requests(), 2)
			first := model.Requests()[0]
			require.Len(t, first.Messages, 1)
			require.Equal(t, "user", first.Messages[0].Role)
			require.Contains(t, first.Messages[0].Content, description)
			require.Equal(t, first.Messages[0], model.Requests()[1].Messages[0])
			require.NotEmpty(t, first.System)
			require.NotContains(t, first.System, description)
		})

		t.Run("each request has effort high when the request leaves the effort unset", func(t *testing.T) {
			model := llm.NewFake(answer(fenced(inboundEmailWithNoReads(t)), 1, 1), answer(fenced(inboundEmail), 1, 1))

			_, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.Len(t, model.Requests(), 2)
			for _, request := range model.Requests() {
				require.Equal(t, llm.EffortHigh, request.Effort)
			}
		})

		t.Run("each request has the effort that the request sets", func(t *testing.T) {
			model := llm.NewFake(answer(fenced(inboundEmailWithNoReads(t)), 1, 1), answer(fenced(inboundEmail), 1, 1))

			_, err := generate.DraftModel(context.Background(), model, generate.DraftRequest{Description: description, Effort: llm.EffortLow})
			require.NoError(t, err)

			require.Len(t, model.Requests(), 2)
			for _, request := range model.Requests() {
				require.Equal(t, llm.EffortLow, request.Effort)
			}
		})

		t.Run("a limit below 0 gives an error and sends no request", func(t *testing.T) {
			model := llm.NewFake(answer(fenced(inboundEmail), 1, 1))

			draft, err := generate.DraftModel(context.Background(), model, generate.DraftRequest{Description: description, MaxAttempts: -1})

			require.Error(t, err)
			require.Equal(t, generate.Draft{}, draft)
			require.Empty(t, model.Requests())
		})
	})

	t.Run("draft", func(t *testing.T) {
		t.Run("an answer that passes the check converges at attempt 1 with its source and the tokens of the call", func(t *testing.T) {
			checked(t, inboundEmail)
			model := llm.NewFake(answer(fenced(inboundEmail), 9000, 3100))

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.Equal(t, generate.Draft{
				Source:      inboundEmail,
				Converged:   true,
				Attempts:    1,
				Assumptions: inboundAssumptions,
				Rules:       inboundRules,
				Usage:       llm.Usage{InputTokens: 9000, OutputTokens: 3100},
			}, draft)
		})

		t.Run("an answer that fails the check goes back with each diagnostic and its rule name, and the next answer converges at attempt 2 with the tokens of both calls", func(t *testing.T) {
			checked(t, inboundEmailWithNoReads(t), "view/never-read", "automation/missing-todo-list")
			model := llm.NewFake(answer(fenced(inboundEmailWithNoReads(t)), 6000, 2500), answer(fenced(inboundEmail), 8210, 2620))

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.Equal(t, generate.Draft{
				Source:      inboundEmail,
				Converged:   true,
				Attempts:    2,
				Assumptions: inboundAssumptions,
				Rules:       inboundRules,
				Usage:       llm.Usage{InputTokens: 14210, OutputTokens: 5120},
			}, draft)
			second := model.Requests()[1].Messages
			feedback := second[len(second)-1]
			require.Equal(t, "user", feedback.Role)
			require.Contains(t, feedback.Content, "[view/never-read]")
			require.Contains(t, feedback.Content, "[automation/missing-todo-list]")
		})

		t.Run("an answer whose only diagnostics are of severity info goes back to the model", func(t *testing.T) {
			infos := checked(t, inboundEmailWithSpec(t), "spec/no-rejection-path", "spec/command-without-spec")
			for _, entry := range infos {
				require.Equal(t, diagnostic.Info, entry.Severity)
			}
			model := llm.NewFake(answer(fenced(inboundEmailWithSpec(t)), 1, 1), answer(fenced(inboundEmail), 1, 1))

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.Equal(t, 2, draft.Attempts)
			require.True(t, draft.Converged)
			second := model.Requests()[1].Messages
			require.Contains(t, second[len(second)-1].Content, "[spec/no-rejection-path]")
		})

		t.Run("with a limit of 1, an answer whose only diagnostics are of severity info does not converge and holds both diagnostics", func(t *testing.T) {
			infos := checked(t, inboundEmailWithSpec(t), "spec/no-rejection-path", "spec/command-without-spec")
			model := llm.NewFake(answer(fenced(inboundEmailWithSpec(t)), 700, 300), answer(fenced(inboundEmail), 1, 1))

			draft, err := generate.DraftModel(context.Background(), model, generate.DraftRequest{Description: description, MaxAttempts: 1})
			require.NoError(t, err)

			require.Equal(t, generate.Draft{
				Source:      inboundEmailWithSpec(t),
				Attempts:    1,
				Assumptions: inboundAssumptions,
				Rules:       inboundRules,
				Diagnostics: infos,
				Usage:       llm.Usage{InputTokens: 700, OutputTokens: 300},
			}, draft)
			require.Len(t, model.Requests(), 1)
		})

		t.Run("four answers that each fail the check give the fourth answer that did not converge, with its diagnostics, and no fifth request", func(t *testing.T) {
			fourth := checked(t, inboundEmailWithSpec(t), "spec/no-rejection-path", "spec/command-without-spec")
			model := llm.NewFake(
				answer(fenced(inboundEmailWithNoReads(t)), 100, 10),
				answer(fenced(inboundEmailWithNoReads(t)), 200, 20),
				answer(fenced(inboundEmailWithNoReads(t)), 300, 30),
				answer(fenced(inboundEmailWithSpec(t)), 400, 40),
				answer(fenced(inboundEmail), 1, 1),
			)

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.Equal(t, generate.Draft{
				Source:      inboundEmailWithSpec(t),
				Attempts:    4,
				Assumptions: inboundAssumptions,
				Rules:       inboundRules,
				Diagnostics: fourth,
				Usage:       llm.Usage{InputTokens: 1000, OutputTokens: 100},
			}, draft)
			require.Len(t, model.Requests(), 4)
		})

		t.Run("with a limit of 2, two answers that each fail the check give 2 attempts and no third request", func(t *testing.T) {
			second := checked(t, inboundEmailWithSpec(t), "spec/no-rejection-path", "spec/command-without-spec")
			model := llm.NewFake(
				answer(fenced(inboundEmailWithNoReads(t)), 100, 10),
				answer(fenced(inboundEmailWithSpec(t)), 200, 20),
				answer(fenced(inboundEmail), 1, 1),
			)

			draft, err := generate.DraftModel(context.Background(), model, generate.DraftRequest{Description: description, MaxAttempts: 2})
			require.NoError(t, err)

			require.Equal(t, generate.Draft{
				Source:      inboundEmailWithSpec(t),
				Attempts:    2,
				Assumptions: inboundAssumptions,
				Rules:       inboundRules,
				Diagnostics: second,
				Usage:       llm.Usage{InputTokens: 300, OutputTokens: 30},
			}, draft)
			require.Len(t, model.Requests(), 2)
		})

		t.Run("four answers that hold no emod source give a draft that did not converge, with the diagnostic that the answer holds no emod source", func(t *testing.T) {
			empty := answer("I could not draft it.\n```emod\n```\n", 50, 5)
			model := llm.NewFake(empty, empty, empty, empty)

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.Equal(t, generate.Draft{
				Attempts: 4,
				Diagnostics: []*diagnostic.Entry{{
					Filename: draftFilename,
					Line:     1,
					Message:  "the answer holds no emod source",
					Severity: diagnostic.Error,
				}},
				Usage: llm.Usage{InputTokens: 200, OutputTokens: 20},
			}, draft)
		})
	})

	t.Run("assumptions and rules", func(t *testing.T) {
		t.Run("an assumption and a rule written with spaces and tabs around the mark, the word, the number and the colon are read with their texts trimmed", func(t *testing.T) {
			spaced := replaced(t, inboundEmail,
				"# Assumption 2: Nobody checks a classification before the system acts on it.\n",
				"#\t Assumption \t2\t :  \tNobody checks a classification before the system acts on it. \t\n")
			spaced = replaced(t, spaced,
				"    # Rule: an email gets exactly one classification.\n",
				"    #  Rule\t :\t an email gets exactly one classification.  \n")
			model := llm.NewFake(answer(fenced(spaced), 1, 1))

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.Equal(t, inboundAssumptions, draft.Assumptions)
			require.Equal(t, inboundRules, draft.Rules)
		})

		t.Run("an assumption above the version line, also above model, is read with those below it", func(t *testing.T) {
			assumption := "# Assumption 1: The mail provider sends each email to the system as an external event.\n"
			above := assumption + replaced(t, inboundEmail, assumption, "")
			model := llm.NewFake(answer(fenced(above), 1, 1))

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.Equal(t, inboundAssumptions, draft.Assumptions)
		})

		t.Run("a rule above a slice of an aggregate and a rule above a slice that a context in mode dcb declares are read in the order of the slices", func(t *testing.T) {
			model := llm.NewFake(answer(fenced(library), 1, 1))

			draft, err := generate.DraftModel(context.Background(), model, generate.DraftRequest{Description: description, MaxAttempts: 1})
			require.NoError(t, err)

			require.Equal(t, []string{"A member borrows each copy at the desk."}, draft.Assumptions)
			require.Equal(t, []generate.Rule{
				{Slice: "List Titles", Text: "a title has one entry in the catalogue."},
				{Slice: "Borrow a Copy", Text: "a member holds at most five copies at one time."},
			}, draft.Rules)
		})

		t.Run("an assumption above a context and a rule above an aggregate give no assumption and no rule", func(t *testing.T) {
			moved := replaced(t, inboundEmail, "# Assumption 1: The mail provider sends each email to the system as an external event.\n", "")
			moved = replaced(t, moved, "# Assumption 2: Nobody checks a classification before the system acts on it.\n", "")
			moved = replaced(t, moved, "    # Rule: an email gets exactly one classification.\n", "")
			moved = replaced(t, moved, "context \"InboundEmail\" {\n", "# Assumption 1: The mail provider sends each email to the system as an external event.\ncontext \"InboundEmail\" {\n")
			moved = replaced(t, moved, "  aggregate \"Email\" {\n", "  # Rule: an email gets exactly one classification.\n  aggregate \"Email\" {\n")
			model := llm.NewFake(answer(fenced(moved), 1, 1))

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.True(t, draft.Converged)
			require.Empty(t, draft.Assumptions)
			require.Empty(t, draft.Rules)
		})

		t.Run("a draft that did not converge gives the assumptions and the rules of its last answer", func(t *testing.T) {
			model := llm.NewFake(answer(fenced(inboundEmailWithNoReads(t)), 1, 1))

			draft, err := generate.DraftModel(context.Background(), model, generate.DraftRequest{Description: description, MaxAttempts: 1})
			require.NoError(t, err)

			require.False(t, draft.Converged)
			require.Equal(t, inboundAssumptions, draft.Assumptions)
			require.Equal(t, inboundRules, draft.Rules)
		})
	})

	t.Run("grammar", func(t *testing.T) {
		t.Run("the system prompt holds the CUE schema of emod", func(t *testing.T) {
			require.Contains(t, systemOf(t), cue.Schema)
		})

		t.Run("each lint rule starts a line of the system prompt, with its description later on that line", func(t *testing.T) {
			system := systemOf(t)
			rules := linter.Rules()
			require.NotEmpty(t, rules)

			for _, rule := range rules {
				require.Regexp(t, `(?m)^\W*`+regexp.QuoteMeta(rule.Name)+`\b.*`+regexp.QuoteMeta(rule.Description), system)
			}
		})

		t.Run("the system prompt holds the example all_patterns, and neither the other examples nor the grounding of an edit", func(t *testing.T) {
			system := systemOf(t)

			require.Contains(t, system, fileText(t, "../../../examples/all_patterns.emod"))
			require.NotContains(t, system, fileText(t, "../../../examples/dcb_model.emod"))
			require.NotContains(t, system, fileText(t, "../../../examples/specs_hotel.emod"))
			require.NotContains(t, system, grounding.Text())
		})

		t.Run("the system prompt holds the whole summary of the reference", func(t *testing.T) {
			require.Contains(t, systemOf(t), fileText(t, "prompt/dsl-summary.md"))
		})

		t.Run("the summary names each construct of the story in a heading or at the start of a list item, and the call external", func(t *testing.T) {
			summary := fileText(t, "prompt/dsl-summary.md")

			for _, construct := range []string{"command", "view", "automation", "translation", "screen", "shows", "flow", "fields", "source", "type", "description"} {
				require.Regexp(t, "(?m)^(#+|-)[ \\t]+`?"+construct+`\b`, summary)
			}
			require.Contains(t, summary, "external(")
		})

		t.Run("each fenced emod block of the summary passes the check, is what emod fmt prints for it, and holds no spec and no invariants", func(t *testing.T) {
			blocks := emodBlocksIn(fileText(t, "prompt/dsl-summary.md"))
			require.NotEmpty(t, blocks)

			for _, block := range blocks {
				require.Empty(t, oracle.Check(block, "dsl-summary.md"))
				model, diagnostics := oracle.Parse(block, "dsl-summary.md")
				require.Empty(t, diagnostics)
				require.Equal(t, formatter.Format(model), block)
				for _, slice := range model.AllSlices() {
					require.Empty(t, slice.Specs, slice.Name)
				}
				for _, context := range model.Contexts {
					require.Empty(t, context.Invariants, context.Name)
					for _, aggregate := range context.Aggregates {
						require.Empty(t, aggregate.Invariants, aggregate.Name)
					}
				}
			}
		})

		t.Run("each lint rule that the summary names is a rule of the check", func(t *testing.T) {
			var names []string
			for _, match := range summaryRuleName.FindAllStringSubmatch(fileText(t, "prompt/dsl-summary.md"), -1) {
				names = append(names, match[1])
			}
			require.NotEmpty(t, names)

			for _, name := range names {
				_, err := linter.RuleDescription(name)
				require.NoError(t, err, name)
			}
		})
	})

	t.Run("house rules", func(t *testing.T) {
		t.Run("the system prompt shows the form of the assumption comment numbered from 1, and the form of the rule comment, each at the start of a line", func(t *testing.T) {
			system := systemOf(t)

			require.Regexp(t, `(?m)^[ \t]*#[ \t]*Assumption[ \t]+1[ \t]*:[ \t]*\S.*\n[ \t]*#[ \t]*Assumption[ \t]+2[ \t]*:[ \t]*\S`, system)
			require.Regexp(t, `(?m)^[ \t]*#[ \t]*Rule[ \t]*:[ \t]*\S`, system)
		})

		t.Run("the system prompt states the house rules after the grammar, and does not hold the description", func(t *testing.T) {
			system := systemOf(t)
			example := fileText(t, "../../../examples/all_patterns.emod")

			require.Contains(t, system, cue.Schema)
			require.Contains(t, system, fileText(t, "prompt/dsl-summary.md"))
			require.Contains(t, system, example)
			afterGrammar := system[strings.Index(system, example)+len(example):]
			require.Regexp(t, `(?m)^[ \t]*#[ \t]*Assumption[ \t]+1[ \t]*:`, afterGrammar)
			require.Regexp(t, `(?m)^[ \t]*#[ \t]*Rule[ \t]*:`, afterGrammar)
			require.NotContains(t, system, description)
		})
	})

	t.Run("answers", func(t *testing.T) {
		t.Run("the answers 1A, 2B, 3A and 4A send the description, the text of each question and the text of each picked choice, and no other choice", func(t *testing.T) {
			turn := turnOf(t, withAnswers(
				generate.Answer{Number: 1, Letter: "A"},
				generate.Answer{Number: 2, Letter: "B"},
				generate.Answer{Number: 3, Letter: "A"},
				generate.Answer{Number: 4, Letter: "A"},
			))

			require.Contains(t, turn, description)
			for _, text := range []string{
				"How does an email reach the system?",
				"The mail provider sends each email to the system",
				"Does a person check a classification before the system acts on it?",
				"No, the system acts at once",
				"Who works a support case after it opens?",
				"The case system of the support team, outside this model",
				"Can one email get two classifications?",
				"No, an email gets exactly one classification",
			} {
				require.Contains(t, turn, text)
			}
			for _, text := range []string{
				"A person forwards each email",
				"Yes, an agent approves each one",
				"This model, with its own slices for the agent",
				"Yes, a later classification replaces the earlier one",
			} {
				require.NotContains(t, turn, text)
			}
		})

		t.Run("a free answer to question 2 sends its text, and no choice of question 2 as its answer", func(t *testing.T) {
			turn := turnOf(t, withAnswers(
				generate.Answer{Number: 1, Letter: "A"},
				generate.Answer{Number: 2, Text: "  Only a complaint waits for an agent  "},
				generate.Answer{Number: 3, Letter: "A"},
				generate.Answer{Number: 4, Letter: "A"},
			))

			question := paragraphOf(t, turn, "Does a person check a classification before the system acts on it?")
			require.Contains(t, question, "Only a complaint waits for an agent")
			require.NotContains(t, turn, "Yes, an agent approves each one")
			require.NotContains(t, turn, "No, the system acts at once")
		})

		t.Run("an open question goes with its choices as a gap, as it does when no question has an answer, apart from the answered questions", func(t *testing.T) {
			open := "Who works a support case after it opens?"
			turn := turnOf(t, withAnswers(
				generate.Answer{Number: 1, Letter: "A"},
				generate.Answer{Number: 2, Letter: "B"},
				generate.Answer{Number: 4, Letter: "A"},
			))
			allOpen := turnOf(t, withAnswers())
			allAnswered := turnOf(t, withAnswers(
				generate.Answer{Number: 1, Letter: "A"},
				generate.Answer{Number: 2, Letter: "B"},
				generate.Answer{Number: 3, Letter: "A"},
				generate.Answer{Number: 4, Letter: "A"},
			))

			gap := paragraphOf(t, turn, open)
			require.Contains(t, gap, "The case system of the support team, outside this model")
			require.Contains(t, gap, "This model, with its own slices for the agent")
			require.Equal(t, paragraphOf(t, allOpen, open), gap)
			require.NotEqual(t, paragraphOf(t, allAnswered, open), gap)
			for _, text := range []string{"How does an email reach the system?", "Does a person check a classification before the system acts on it?", "Can one email get two classifications?"} {
				require.Equal(t, paragraphOf(t, allAnswered, text), paragraphOf(t, turn, text))
				require.Less(t, strings.Index(turn, text), strings.Index(turn, open))
			}
			lastAnswered := paragraphOf(t, turn, "Can one email get two classifications?")
			between := turn[strings.Index(turn, lastAnswered)+len(lastAnswered) : strings.Index(turn, gap)]
			require.Contains(t, between, "assumption")
		})

		t.Run("a turn with each question open and a turn with each question answered share no line but those of the description and the questions", func(t *testing.T) {
			allOpen := turnOf(t, withAnswers())
			allAnswered := strings.Split(turnOf(t, withAnswers(
				generate.Answer{Number: 1, Letter: "A"},
				generate.Answer{Number: 2, Letter: "B"},
				generate.Answer{Number: 3, Letter: "A"},
				generate.Answer{Number: 4, Letter: "A"},
			)), "\n")
			beforeQuestions, _, _ := strings.Cut(turnOf(t, classifyEmail()), description)
			introduction := strings.Split(beforeQuestions+description, "\n")

			for _, line := range strings.Split(allOpen, "\n") {
				if !slices.Contains(allAnswered, line) || slices.Contains(introduction, line) {
					continue
				}
				require.True(t, slices.ContainsFunc(workedQuestions(), func(question generate.Question) bool {
					return strings.Contains(line, question.Text)
				}), "the line %q is in both turns and holds no question", line)
			}
		})

		t.Run("a request with no questions sends the description and asks for each gap of the description as an assumption, with no line of the questions", func(t *testing.T) {
			skipped := turnOf(t, classifyEmail())
			questionLines := strings.Split(turnOf(t, withAnswers())+turnOf(t, withAnswers(
				generate.Answer{Number: 1, Letter: "A"},
				generate.Answer{Number: 2, Letter: "B"},
				generate.Answer{Number: 3, Letter: "A"},
				generate.Answer{Number: 4, Letter: "A"},
			)), "\n")

			_, afterDescription, found := strings.Cut(skipped, description)
			require.True(t, found)
			require.Contains(t, afterDescription, "assumption")
			for _, line := range strings.Split(afterDescription, "\n") {
				if strings.TrimSpace(line) != "" {
					require.NotContains(t, questionLines, line)
				}
			}
		})

		t.Run("an answer that does not fit the questions gives an error that names its question, with no request and an empty draft", func(t *testing.T) {
			for name, refused := range map[string]struct {
				answers  []generate.Answer
				question string
			}{
				"an answer to a question that does not exist": {
					answers:  []generate.Answer{{Number: 1, Letter: "A"}, {Number: 9, Letter: "A"}},
					question: "question 9",
				},
				"a letter that its question has no choice for": {
					answers:  []generate.Answer{{Number: 1, Letter: "A"}, {Number: 3, Letter: "E"}},
					question: "question 3",
				},
				"two answers to one question": {
					answers:  []generate.Answer{{Number: 1, Letter: "A"}, {Number: 2, Letter: "A"}, {Number: 2, Text: "Only a complaint waits"}},
					question: "question 2",
				},
				"an answer with both a letter and a text": {
					answers:  []generate.Answer{{Number: 1, Letter: "A"}, {Number: 4, Letter: "A", Text: "No, never"}},
					question: "question 4",
				},
				"an answer with neither a letter nor a text": {
					answers:  []generate.Answer{{Number: 2, Letter: "B"}, {Number: 1, Text: " \t"}},
					question: "question 1",
				},
			} {
				t.Run(name, func(t *testing.T) {
					model := llm.NewFake(answer(fenced(inboundEmail), 1, 1))

					draft, err := generate.DraftModel(context.Background(), model, withAnswers(refused.answers...))

					require.ErrorContains(t, err, refused.question)
					require.Empty(t, model.Requests())
					require.Equal(t, generate.Draft{}, draft)
				})
			}
		})
	})

	t.Run("progress", func(t *testing.T) {
		type reported struct {
			attempt       generate.Attempt
			requestsSoFar int
		}

		t.Run("an answer that fails the check, then one that passes, report attempt 1 of 4 with its diagnostics before the second request, then attempt 2 of 4 with no diagnostic", func(t *testing.T) {
			first := checked(t, inboundEmailWithNoReads(t), "view/never-read", "automation/missing-todo-list")
			model := llm.NewFake(answer(fenced(inboundEmailWithNoReads(t)), 1, 1), answer(fenced(inboundEmail), 1, 1))
			var reports []reported

			_, err := generate.DraftModel(context.Background(), model, classifyEmail(),
				generate.WithProgress(func(attempt generate.Attempt) {
					reports = append(reports, reported{attempt: attempt, requestsSoFar: len(model.Requests())})
				}))
			require.NoError(t, err)

			require.Equal(t, []reported{
				{attempt: generate.Attempt{Number: 1, MaxAttempts: 4, Diagnostics: first}, requestsSoFar: 1},
				{attempt: generate.Attempt{Number: 2, MaxAttempts: 4}, requestsSoFar: 2},
			}, reports)
		})

		t.Run("with a limit of 2, each report names the limit 2", func(t *testing.T) {
			first := checked(t, inboundEmailWithNoReads(t), "view/never-read", "automation/missing-todo-list")
			second := checked(t, inboundEmailWithSpec(t), "spec/no-rejection-path", "spec/command-without-spec")
			model := llm.NewFake(answer(fenced(inboundEmailWithNoReads(t)), 1, 1), answer(fenced(inboundEmailWithSpec(t)), 1, 1))
			var attempts []generate.Attempt

			_, err := generate.DraftModel(context.Background(), model, generate.DraftRequest{Description: description, MaxAttempts: 2},
				generate.WithProgress(func(attempt generate.Attempt) { attempts = append(attempts, attempt) }))
			require.NoError(t, err)

			require.Equal(t, []generate.Attempt{
				{Number: 1, MaxAttempts: 2, Diagnostics: first},
				{Number: 2, MaxAttempts: 2, Diagnostics: second},
			}, attempts)
		})

		t.Run("a model that answers a draft that fails the check and then fails reports attempt 1 only", func(t *testing.T) {
			first := checked(t, inboundEmailWithNoReads(t), "view/never-read", "automation/missing-todo-list")
			model := llm.NewFake(answer(fenced(inboundEmailWithNoReads(t)), 1, 1)).WithError(errors.New("the provider is unavailable"))
			var attempts []generate.Attempt

			_, err := generate.DraftModel(context.Background(), model, classifyEmail(),
				generate.WithProgress(func(attempt generate.Attempt) { attempts = append(attempts, attempt) }))
			require.Error(t, err)

			require.Equal(t, []generate.Attempt{
				{Number: 1, MaxAttempts: 4, Diagnostics: first},
			}, attempts)
		})
	})

	t.Run("failures", func(t *testing.T) {
		t.Run("a model that answers a draft that fails the check and then fails gives its error and only the tokens of both calls", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewFake(answer(fenced(inboundEmailWithNoReads(t)), 6000, 2500)).WithError(unavailable).WithUsage(llm.Usage{InputTokens: 300, OutputTokens: 5})

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())

			require.ErrorIs(t, err, unavailable)
			require.Equal(t, generate.Draft{Usage: llm.Usage{InputTokens: 6300, OutputTokens: 2505}}, draft)
		})

		t.Run("a model that fails at the first call gives its error and only the tokens of that call", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewBroken().WithError(unavailable).WithUsage(llm.Usage{InputTokens: 400, OutputTokens: 7})

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())

			require.ErrorIs(t, err, unavailable)
			require.Equal(t, generate.Draft{Usage: llm.Usage{InputTokens: 400, OutputTokens: 7}}, draft)
		})

		t.Run("a call that the caller cancels before the model answers gives the cancel and an empty draft", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				answered := make(chan struct {
					draft generate.Draft
					err   error
				}, 1)
				go func() {
					draft, err := generate.DraftModel(ctx, llm.NewUnresponsive(), classifyEmail())
					answered <- struct {
						draft generate.Draft
						err   error
					}{draft, err}
				}()
				synctest.Wait()

				cancel()
				got := <-answered

				require.ErrorIs(t, got.err, context.Canceled)
				require.Equal(t, generate.Draft{}, got.draft)
			})
		})
	})
}
