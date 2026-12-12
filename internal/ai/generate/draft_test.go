//go:build unit

package generate_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/hpcsc/emod/internal/ai/generate"
	"github.com/hpcsc/emod/internal/diagnostic"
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
				Source:    inboundEmail,
				Converged: true,
				Attempts:  1,
				Usage:     llm.Usage{InputTokens: 9000, OutputTokens: 3100},
			}, draft)
		})

		t.Run("an answer that fails the check goes back with each diagnostic and its rule name, and the next answer converges at attempt 2 with the tokens of both calls", func(t *testing.T) {
			checked(t, inboundEmailWithNoReads(t), "view/never-read", "automation/missing-todo-list")
			model := llm.NewFake(answer(fenced(inboundEmailWithNoReads(t)), 6000, 2500), answer(fenced(inboundEmail), 8210, 2620))

			draft, err := generate.DraftModel(context.Background(), model, classifyEmail())
			require.NoError(t, err)

			require.Equal(t, generate.Draft{
				Source:    inboundEmail,
				Converged: true,
				Attempts:  2,
				Usage:     llm.Usage{InputTokens: 14210, OutputTokens: 5120},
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
