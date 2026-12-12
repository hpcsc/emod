//go:build unit

package repair_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/repair"
	"github.com/hpcsc/emod/internal/llm/schema"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

var (
	cleanSource       = test.BillingPayments
	unparseableSource = test.Unparseable
	invalidSource     = strings.Replace(test.BillingPayments, "TakePayment -> PaymentTaken", "TakePayment -> PaymentRefunded", 1)
	warnedSource      = strings.ReplaceAll(test.BillingPayments, "PaymentTaken", "PaymentUpdated")
	twiceWarnedSource = strings.ReplaceAll(warnedSource, "TakePayment", "PaymentProcessed")
)

func newRequest() llm.GenerateRequest {
	return llm.GenerateRequest{
		System:   "You write emod models.",
		Messages: []llm.Message{{Role: "user", Content: "Model a payment that a customer takes."}},
		Effort:   llm.EffortLow,
	}
}

func answer(text string) llm.Response {
	return llm.Response{Text: text, Usage: llm.Usage{InputTokens: 1, OutputTokens: 1}}
}

func withRule(entries []*diagnostic.Entry, rule string) []*diagnostic.Entry {
	var matching []*diagnostic.Entry
	for _, entry := range entries {
		if entry.RuleName == rule {
			matching = append(matching, entry)
		}
	}
	return matching
}

func notConformingError(t *testing.T, text string) error {
	t.Helper()

	output, err := schema.Parse(json.RawMessage(`{"type": "object", "required": ["name", "fields"]}`))
	require.NoError(t, err)
	err = output.Check(text)
	require.Error(t, err)
	return err
}

func assembleFrom(sources map[string]string) func(string) (string, error) {
	return func(text string) (string, error) {
		return sources[text], nil
	}
}

func notesOf(t *testing.T, text string) string {
	t.Helper()

	outcome, err := repair.Generate(context.Background(), llm.NewFake(answer(text)), newRequest(), 1)
	require.NoError(t, err)

	return outcome.Notes()
}

func TestGenerate(t *testing.T) {
	t.Run("convergence", func(t *testing.T) {
		t.Run("returns the first answer when it passes the oracle", func(t *testing.T) {
			model := llm.NewFake(answer(cleanSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, cleanSource, outcome.Source)
			require.Equal(t, 1, outcome.Attempts)
			require.Empty(t, outcome.Diagnostics)
			require.Len(t, model.Requests(), 1)
		})

		t.Run("returns a repaired answer that passes the oracle on a later attempt", func(t *testing.T) {
			model := llm.NewFake(answer(unparseableSource), answer(invalidSource), answer(cleanSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, cleanSource, outcome.Source)
			require.Equal(t, 3, outcome.Attempts)
			require.Empty(t, outcome.Diagnostics)
		})

		t.Run("reads the source out of a fenced code block", func(t *testing.T) {
			model := llm.NewFake(answer("```hcl\n" + cleanSource + "```\n"))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, cleanSource, outcome.Source)
		})

		t.Run("reads the source out of a fenced code block that prose surrounds", func(t *testing.T) {
			model := llm.NewFake(answer("Here is the model:\n```hcl\n" + cleanSource + "```\nIt has one slice.\n"))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, cleanSource, outcome.Source)
		})
	})

	t.Run("repair", func(t *testing.T) {
		t.Run("sends each failing source and its diagnostics back to the model", func(t *testing.T) {
			model := llm.NewFake(answer(unparseableSource), answer(invalidSource), answer(cleanSource))

			_, err := repair.Generate(context.Background(), model, newRequest(), 3)
			require.NoError(t, err)

			messages := model.Requests()[2].Messages
			require.Len(t, messages, 5)
			require.Equal(t, newRequest().Messages[0], messages[0])
			require.Equal(t, llm.Message{Role: "assistant", Content: unparseableSource}, messages[1])
			require.Equal(t, llm.Message{Role: "assistant", Content: invalidSource}, messages[3])
			for _, pair := range []struct {
				feedback llm.Message
				source   string
			}{
				{feedback: messages[2], source: unparseableSource},
				{feedback: messages[4], source: invalidSource},
			} {
				require.Equal(t, "user", pair.feedback.Role)
				diagnostics := oracle.Check(pair.source, "generated.emod")
				require.NotEmpty(t, diagnostics)
				for _, diagnostic := range diagnostics {
					require.Contains(t, pair.feedback.Content, diagnostic.String())
				}
			}
		})

		t.Run("asks again for a source when an answer holds none", func(t *testing.T) {
			for _, blank := range []string{"", "   \n", "```hcl\n```\n"} {
				t.Run(strconv.Quote(blank), func(t *testing.T) {
					model := llm.NewFake(answer(blank), answer(cleanSource))

					outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)
					require.NoError(t, err)

					require.True(t, outcome.Converged)
					require.Equal(t, 2, outcome.Attempts)
					require.Equal(t, cleanSource, outcome.Source)
					require.Contains(t, model.Requests()[1].Messages[2].Content, "generated.emod:1: the answer holds no emod source")
				})
			}
		})

		t.Run("does not write into the messages of the request that the caller gave", func(t *testing.T) {
			base := newRequest()
			base.Messages = append(make([]llm.Message, 0, 8), base.Messages...)
			first := llm.NewFake(answer(unparseableSource), answer(cleanSource))
			second := llm.NewFake(answer(invalidSource), answer(cleanSource))

			_, err := repair.Generate(context.Background(), first, base, 3)
			require.NoError(t, err)
			_, err = repair.Generate(context.Background(), second, base, 3)
			require.NoError(t, err)

			require.Equal(t, unparseableSource, first.Requests()[1].Messages[1].Content)
			require.Equal(t, invalidSource, second.Requests()[1].Messages[1].Content)
		})

		t.Run("keeps the system prompt and effort of the request on every attempt", func(t *testing.T) {
			model := llm.NewFake(answer(unparseableSource), answer(cleanSource))

			_, err := repair.Generate(context.Background(), model, newRequest(), 3)
			require.NoError(t, err)

			retry := model.Requests()[1]
			require.Equal(t, "You write emod models.", retry.System)
			require.Equal(t, llm.EffortLow, retry.Effort)
		})

	})

	t.Run("non-convergence", func(t *testing.T) {
		t.Run("reports that it did not converge when every attempt fails the oracle", func(t *testing.T) {
			model := llm.NewFake(answer(unparseableSource), answer(unparseableSource), answer(invalidSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)
			require.NoError(t, err)

			require.False(t, outcome.Converged)
			require.Equal(t, invalidSource, outcome.Source)
			require.Equal(t, 3, outcome.Attempts)
			require.Equal(t, oracle.Check(invalidSource, "generated.emod"), outcome.Diagnostics)
		})

		t.Run("asks the model no more times than the attempt bound", func(t *testing.T) {
			model := llm.NewFake(answer(unparseableSource), answer(unparseableSource), answer(unparseableSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 2)
			require.NoError(t, err)

			require.False(t, outcome.Converged)
			require.Equal(t, 2, outcome.Attempts)
			require.Len(t, model.Requests(), 2)
		})

		t.Run("asks the model once and repairs nothing with an attempt bound of one", func(t *testing.T) {
			model := llm.NewFake(answer(unparseableSource), answer(cleanSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 1)
			require.NoError(t, err)

			require.False(t, outcome.Converged)
			require.Equal(t, 1, outcome.Attempts)
			require.Len(t, model.Requests(), 1)
		})

		t.Run("reports that it did not converge when no answer holds a source", func(t *testing.T) {
			model := llm.NewFake(answer(""), answer(""))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 2)
			require.NoError(t, err)

			require.False(t, outcome.Converged)
			require.Len(t, outcome.Diagnostics, 1)
			require.Equal(t, "the answer holds no emod source", outcome.Diagnostics[0].Message)
			require.Equal(t, diagnostic.Error, outcome.Diagnostics[0].Severity)
		})

		t.Run("rejects an attempt bound below one without asking the model", func(t *testing.T) {
			model := llm.NewFake(answer(cleanSource))

			_, err := repair.Generate(context.Background(), model, newRequest(), 0)

			require.ErrorContains(t, err, "at least 1")
			require.Empty(t, model.Requests())
		})
	})

	t.Run("progress", func(t *testing.T) {
		t.Run("reports each attempt with its number, the attempt bound, its diagnostics and its usage", func(t *testing.T) {
			model := llm.NewFake(
				llm.Response{Text: unparseableSource, Usage: llm.Usage{InputTokens: 100, OutputTokens: 20}},
				llm.Response{Text: cleanSource, Usage: llm.Usage{InputTokens: 50, OutputTokens: 7}},
			)
			var attempts []repair.Attempt

			_, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithProgress(func(attempt repair.Attempt) { attempts = append(attempts, attempt) }))

			require.NoError(t, err)
			require.Equal(t, []repair.Attempt{
				{Number: 1, MaxAttempts: 3, Diagnostics: oracle.Check(unparseableSource, "generated.emod"), Usage: llm.Usage{InputTokens: 100, OutputTokens: 20}},
				{Number: 2, MaxAttempts: 3, Diagnostics: oracle.Check(cleanSource, "generated.emod"), Usage: llm.Usage{InputTokens: 50, OutputTokens: 7}},
			}, attempts)
		})

		t.Run("reports every attempt up to the bound when no answer converges", func(t *testing.T) {
			model := llm.NewFake(answer(unparseableSource), answer(unparseableSource), answer(unparseableSource))
			var numbers []int

			_, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithProgress(func(attempt repair.Attempt) { numbers = append(numbers, attempt.Number) }))

			require.NoError(t, err)
			require.Equal(t, []int{1, 2, 3}, numbers)
		})

		t.Run("reports no attempt for a model call that fails", func(t *testing.T) {
			model := llm.NewBroken().WithError(errors.New("the provider is unavailable"))
			var attempts []repair.Attempt

			_, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithProgress(func(attempt repair.Attempt) { attempts = append(attempts, attempt) }))

			require.Error(t, err)
			require.Empty(t, attempts)
		})
	})

	t.Run("usage", func(t *testing.T) {
		t.Run("sums the usage of every attempt", func(t *testing.T) {
			model := llm.NewFake(
				llm.Response{Text: unparseableSource, Usage: llm.Usage{InputTokens: 100, OutputTokens: 20}},
				llm.Response{Text: cleanSource, Usage: llm.Usage{InputTokens: 50, OutputTokens: 7}},
			)

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)
			require.NoError(t, err)

			require.Equal(t, llm.Usage{InputTokens: 150, OutputTokens: 27}, outcome.Usage)
		})

		t.Run("reports the usage that a failed call spends", func(t *testing.T) {
			model := llm.NewBroken().
				WithError(errors.New("the structured output does not conform to the request schema")).
				WithUsage(llm.Usage{InputTokens: 40, OutputTokens: 9})

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)

			require.ErrorContains(t, err, "does not conform")
			require.Equal(t, llm.Usage{InputTokens: 40, OutputTokens: 9}, outcome.Usage)
		})

		t.Run("keeps the usage of earlier attempts when a later call fails", func(t *testing.T) {
			model := llm.NewFake(llm.Response{Text: unparseableSource, Usage: llm.Usage{InputTokens: 100, OutputTokens: 20}})

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)

			require.ErrorIs(t, err, llm.ErrNoMoreResponses)
			require.Equal(t, llm.Usage{InputTokens: 100, OutputTokens: 20}, outcome.Usage)
		})
	})

	t.Run("failure", func(t *testing.T) {
		t.Run("returns the error of a failed model call", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewBroken().WithError(unavailable)

			_, err := repair.Generate(context.Background(), model, newRequest(), 3)

			require.ErrorIs(t, err, unavailable)
		})

		t.Run("stops at an answer that does not conform to the schema, with the usage of the call", func(t *testing.T) {
			notConforming := notConformingError(t, `{"name": "OrderPlaced"}`)
			model := llm.NewBroken().WithError(notConforming).WithUsage(llm.Usage{InputTokens: 40, OutputTokens: 9})

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)

			require.ErrorIs(t, err, schema.ErrNotConforming)
			require.Equal(t, 0, outcome.Attempts)
			require.Equal(t, llm.Usage{InputTokens: 40, OutputTokens: 9}, outcome.Usage)
		})
	})

	t.Run("baseline", func(t *testing.T) {
		t.Run("an answer that keeps the diagnostics of the baseline converges at attempt 1 and reports no diagnostic", func(t *testing.T) {
			baseline := oracle.Check(warnedSource, "billing.emod")
			require.NotEmpty(t, baseline)
			model := llm.NewFake(answer(warnedSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3, repair.WithBaseline(baseline))
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, 1, outcome.Attempts)
			require.Equal(t, warnedSource, outcome.Source)
			require.Empty(t, outcome.Diagnostics)
		})

		t.Run("an answer that removes a diagnostic of the baseline and adds none converges", func(t *testing.T) {
			model := llm.NewFake(answer(cleanSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3, repair.WithBaseline(oracle.Check(warnedSource, "billing.emod")))
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, 1, outcome.Attempts)
			require.Empty(t, outcome.Diagnostics)
		})

		t.Run("sends an answer that adds a warning back with that warning and with no diagnostic of the baseline", func(t *testing.T) {
			baseline := oracle.Check(warnedSource, "billing.emod")
			added := withRule(oracle.Check(twiceWarnedSource, "generated.emod"), "command-past-tense")
			require.Len(t, added, 1)
			model := llm.NewFake(answer(twiceWarnedSource), answer(warnedSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3, repair.WithBaseline(baseline))
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, 2, outcome.Attempts)
			feedback := model.Requests()[1].Messages[2]
			require.Equal(t, "user", feedback.Role)
			require.Contains(t, feedback.Content, added[0].String())
			for _, entry := range baseline {
				require.NotContains(t, feedback.Content, entry.Message)
			}
		})

		t.Run("names in the feedback each diagnostic that an answer adds to the baseline", func(t *testing.T) {
			checked := oracle.Check(twiceWarnedSource, "generated.emod")
			require.Len(t, checked, 2)
			model := llm.NewFake(answer(twiceWarnedSource), answer(cleanSource))

			_, err := repair.Generate(context.Background(), model, newRequest(), 3, repair.WithBaseline(oracle.Check(cleanSource, "billing.emod")))
			require.NoError(t, err)

			feedback := model.Requests()[1].Messages[2].Content
			for _, entry := range checked {
				require.Contains(t, feedback, entry.String())
			}
		})

		t.Run("does not tell the model to leave out the text around the source", func(t *testing.T) {
			model := llm.NewFake(answer(twiceWarnedSource), answer(warnedSource))

			_, err := repair.Generate(context.Background(), model, newRequest(), 3, repair.WithBaseline(oracle.Check(warnedSource, "billing.emod")))
			require.NoError(t, err)

			require.NotContains(t, model.Requests()[1].Messages[2].Content, "nothing else")
		})

		t.Run("reports for each attempt the diagnostics that its source adds to the baseline", func(t *testing.T) {
			added := withRule(oracle.Check(twiceWarnedSource, "generated.emod"), "command-past-tense")
			model := llm.NewFake(
				llm.Response{Text: twiceWarnedSource, Usage: llm.Usage{InputTokens: 100, OutputTokens: 20}},
				llm.Response{Text: warnedSource, Usage: llm.Usage{InputTokens: 50, OutputTokens: 7}},
			)
			var attempts []repair.Attempt

			_, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithBaseline(oracle.Check(warnedSource, "billing.emod")),
				repair.WithProgress(func(attempt repair.Attempt) { attempts = append(attempts, attempt) }))

			require.NoError(t, err)
			require.Equal(t, []repair.Attempt{
				{Number: 1, MaxAttempts: 3, Diagnostics: added, Usage: llm.Usage{InputTokens: 100, OutputTokens: 20}},
				{Number: 2, MaxAttempts: 3, Diagnostics: nil, Usage: llm.Usage{InputTokens: 50, OutputTokens: 7}},
			}, attempts)
		})

		t.Run("reports the diagnostics that the last source adds to the baseline when no answer converges", func(t *testing.T) {
			added := withRule(oracle.Check(twiceWarnedSource, "generated.emod"), "command-past-tense")
			model := llm.NewFake(answer(twiceWarnedSource), answer(twiceWarnedSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 2, repair.WithBaseline(oracle.Check(warnedSource, "billing.emod")))
			require.NoError(t, err)

			require.False(t, outcome.Converged)
			require.Equal(t, added, outcome.Diagnostics)
		})
	})

	t.Run("assemble", func(t *testing.T) {
		t.Run("an answer whose assembled source passes the check converges at attempt 1 with that source", func(t *testing.T) {
			model := llm.NewFake(answer(`{"specs": []}`))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithAssemble(assembleFrom(map[string]string{`{"specs": []}`: cleanSource})))
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, 1, outcome.Attempts)
			require.Equal(t, cleanSource, outcome.Source)
			require.Len(t, model.Requests(), 1)
		})

		t.Run("sends an answer whose assembled source adds a diagnostic to the baseline back with that diagnostic", func(t *testing.T) {
			baseline := oracle.Check(warnedSource, "billing.emod")
			added := withRule(oracle.Check(twiceWarnedSource, "generated.emod"), "command-past-tense")
			require.Len(t, added, 1)
			model := llm.NewFake(answer(`{"try": 1}`), answer(`{"try": 2}`))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithBaseline(baseline),
				repair.WithAssemble(assembleFrom(map[string]string{`{"try": 1}`: twiceWarnedSource, `{"try": 2}`: warnedSource})))
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, 2, outcome.Attempts)
			require.Equal(t, warnedSource, outcome.Source)
			messages := model.Requests()[1].Messages
			require.Equal(t, llm.Message{Role: "assistant", Content: `{"try": 1}`}, messages[1])
			require.Equal(t, "user", messages[2].Role)
			require.Contains(t, messages[2].Content, added[0].String())
			for _, entry := range baseline {
				require.NotContains(t, messages[2].Content, entry.Message)
			}
		})

		t.Run("reports what the last assembled source adds to the baseline when no answer converges", func(t *testing.T) {
			added := withRule(oracle.Check(twiceWarnedSource, "generated.emod"), "command-past-tense")
			model := llm.NewFake(answer(`{"try": 1}`), answer(`{"try": 2}`))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 2,
				repair.WithBaseline(oracle.Check(warnedSource, "billing.emod")),
				repair.WithAssemble(assembleFrom(map[string]string{`{"try": 1}`: invalidSource, `{"try": 2}`: twiceWarnedSource})))
			require.NoError(t, err)

			require.False(t, outcome.Converged)
			require.Equal(t, 2, outcome.Attempts)
			require.Equal(t, twiceWarnedSource, outcome.Source)
			require.Equal(t, added, outcome.Diagnostics)
		})

		t.Run("gives assemble the text of each answer as the model answers it, with a fence or without one", func(t *testing.T) {
			fenced := "Here are the specs.\n```json\n{\"try\": 1}\n```\n"
			bare := `{"try": 2}`
			var texts []string
			model := llm.NewFake(answer(fenced), answer(bare))

			_, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithAssemble(func(text string) (string, error) {
					texts = append(texts, text)
					return map[string]string{fenced: unparseableSource, bare: cleanSource}[text], nil
				}))
			require.NoError(t, err)

			require.Equal(t, []string{fenced, bare}, texts)
		})

		t.Run("sends the same feedback with each added diagnostic, and asks for no emod source, whatever the order of the options", func(t *testing.T) {
			added := oracle.Check(twiceWarnedSource, "generated.emod")
			require.Len(t, added, 2)
			assemble := repair.WithAssemble(assembleFrom(map[string]string{`{"try": 1}`: twiceWarnedSource, `{"try": 2}`: cleanSource}))
			baseline := repair.WithBaseline(oracle.Check(cleanSource, "billing.emod"))
			assembleFirst := llm.NewFake(answer(`{"try": 1}`), answer(`{"try": 2}`))
			baselineFirst := llm.NewFake(answer(`{"try": 1}`), answer(`{"try": 2}`))

			_, err := repair.Generate(context.Background(), assembleFirst, newRequest(), 3, assemble, baseline)
			require.NoError(t, err)
			_, err = repair.Generate(context.Background(), baselineFirst, newRequest(), 3, baseline, assemble)
			require.NoError(t, err)

			feedback := assembleFirst.Requests()[1].Messages[2].Content
			require.Equal(t, feedback, baselineFirst.Requests()[1].Messages[2].Content)
			for _, entry := range added {
				require.Contains(t, feedback, entry.String())
			}
			require.NotContains(t, feedback, "emod source")
		})

		t.Run("keeps the schema and the effort of the request on every attempt", func(t *testing.T) {
			request := newRequest()
			request.Schema = json.RawMessage(`{"type": "object"}`)
			request.Effort = llm.EffortHigh
			model := llm.NewFake(answer(`{"try": 1}`), answer(`{"try": 2}`))

			_, err := repair.Generate(context.Background(), model, request, 3,
				repair.WithAssemble(assembleFrom(map[string]string{`{"try": 1}`: unparseableSource, `{"try": 2}`: cleanSource})))
			require.NoError(t, err)

			require.Len(t, model.Requests(), 2)
			for _, sent := range model.Requests() {
				require.JSONEq(t, `{"type": "object"}`, string(sent.Schema))
				require.Equal(t, llm.EffortHigh, sent.Effort)
			}
		})

		t.Run("fails an answer that assemble cannot use with one diagnostic that holds the reason", func(t *testing.T) {
			reason := `spec "refuses a sixth copy" names ReserveCopy in when, which is not the command of its gap`
			model := llm.NewFake(answer(`{"try": 1}`), answer(`{"try": 2}`))
			var attempts []repair.Attempt

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithAssemble(func(text string) (string, error) {
					if text == `{"try": 1}` {
						return "", errors.New(reason)
					}
					return cleanSource, nil
				}),
				repair.WithProgress(func(attempt repair.Attempt) { attempts = append(attempts, attempt) }))
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, 2, outcome.Attempts)
			unusable := &diagnostic.Entry{Filename: "generated.emod", Line: 1, Message: reason, Severity: diagnostic.Error}
			require.Equal(t, []*diagnostic.Entry{unusable}, attempts[0].Diagnostics)
			require.Equal(t, reason, attempts[0].UnusableReason)
			require.Empty(t, attempts[1].UnusableReason)
			require.Contains(t, model.Requests()[1].Messages[2].Content, unusable.String())
		})

		t.Run("counts an answer that does not conform to the schema as a failed attempt whose reason the next request sends", func(t *testing.T) {
			notConforming := notConformingError(t, `{"name": "OrderPlaced"}`)
			model := llm.NewScripted(
				llm.Reply{Response: llm.Response{Usage: llm.Usage{InputTokens: 40, OutputTokens: 9}}, Err: notConforming},
				llm.Reply{Response: llm.Response{Text: `{"try": 2}`, Usage: llm.Usage{InputTokens: 50, OutputTokens: 7}}},
			)

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithAssemble(assembleFrom(map[string]string{`{"try": 2}`: cleanSource})))
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, 2, outcome.Attempts)
			require.Equal(t, llm.Usage{InputTokens: 90, OutputTokens: 16}, outcome.Usage)
			require.Equal(t, llm.Message{Role: "assistant", Content: ""}, model.Requests()[1].Messages[1])
			reason := diagnostic.Entry{Filename: "generated.emod", Line: 1, Message: notConforming.Error(), Severity: diagnostic.Error}
			require.Contains(t, model.Requests()[1].Messages[2].Content, reason.String())
		})

		t.Run("reports in its attempt the reason of an answer that does not conform", func(t *testing.T) {
			notConforming := notConformingError(t, `{"name": "OrderPlaced"}`)
			model := llm.NewScripted(
				llm.Reply{Response: answer(`{"try": 1}`)},
				llm.Reply{Err: notConforming},
			)
			var attempts []repair.Attempt

			_, err := repair.Generate(context.Background(), model, newRequest(), 2,
				repair.WithAssemble(assembleFrom(map[string]string{`{"try": 1}`: invalidSource})),
				repair.WithProgress(func(attempt repair.Attempt) { attempts = append(attempts, attempt) }))
			require.NoError(t, err)

			require.Len(t, attempts, 2)
			require.Empty(t, attempts[0].UnusableReason)
			require.Equal(t, notConforming.Error(), attempts[1].UnusableReason)
			require.Equal(t, []*diagnostic.Entry{
				{Filename: "generated.emod", Line: 1, Message: notConforming.Error(), Severity: diagnostic.Error},
			}, attempts[1].Diagnostics)
		})

		t.Run("reports the reason of the last answer that does not conform when no answer converges", func(t *testing.T) {
			last := notConformingError(t, `{"name": "OrderPlaced"}`)
			model := llm.NewScripted(
				llm.Reply{Err: notConformingError(t, "OrderPlaced")},
				llm.Reply{Err: last},
			)

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 2,
				repair.WithAssemble(assembleFrom(map[string]string{})))
			require.NoError(t, err)

			require.False(t, outcome.Converged)
			require.Equal(t, 2, outcome.Attempts)
			require.Equal(t, []*diagnostic.Entry{
				{Filename: "generated.emod", Line: 1, Message: last.Error(), Severity: diagnostic.Error},
			}, outcome.Diagnostics)
		})

		t.Run("stops at a model error that is not about the schema", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewBroken().WithError(unavailable).WithUsage(llm.Usage{InputTokens: 40, OutputTokens: 9})

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithAssemble(assembleFrom(map[string]string{})))

			require.ErrorIs(t, err, unavailable)
			require.Equal(t, 0, outcome.Attempts)
			require.Equal(t, llm.Usage{InputTokens: 40, OutputTokens: 9}, outcome.Usage)
		})

		t.Run("reports the reason of the last unusable answer when no answer converges", func(t *testing.T) {
			model := llm.NewFake(answer(`{"try": 1}`), answer(`{"try": 2}`))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 2,
				repair.WithBaseline(oracle.Check(cleanSource, "billing.emod")),
				repair.WithAssemble(func(text string) (string, error) {
					return "", errors.New("spec 1 cannot be used in " + text)
				}))
			require.NoError(t, err)

			require.False(t, outcome.Converged)
			require.Empty(t, outcome.Source)
			require.Equal(t, []*diagnostic.Entry{
				{Filename: "generated.emod", Line: 1, Message: `spec 1 cannot be used in {"try": 2}`, Severity: diagnostic.Error},
			}, outcome.Diagnostics)
		})
	})

	t.Run("baseline for a source", func(t *testing.T) {
		stateObsessionOf := func(source string) []*diagnostic.Entry {
			return withRule(oracle.Check(source, "baseline.emod"), "state-obsession")
		}

		t.Run("an answer that adds a warning that the baseline of its source holds converges at attempt 1 and reports no diagnostic", func(t *testing.T) {
			require.Len(t, stateObsessionOf(warnedSource), 1)
			model := llm.NewFake(answer(warnedSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3, repair.WithBaselineFor(stateObsessionOf))
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, 1, outcome.Attempts)
			require.Empty(t, outcome.Diagnostics)
		})

		t.Run("the same answer fails its attempt with the warning when the baseline of its source holds nothing", func(t *testing.T) {
			model := llm.NewFake(answer(warnedSource))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 1,
				repair.WithBaselineFor(func(string) []*diagnostic.Entry { return nil }))
			require.NoError(t, err)

			require.False(t, outcome.Converged)
			require.Equal(t, oracle.Check(warnedSource, "generated.emod"), outcome.Diagnostics)
		})

		t.Run("reads the baseline of the source in the fenced block of each answer", func(t *testing.T) {
			var sources []string
			model := llm.NewFake(answer("Here it is.\n```hcl\n"+twiceWarnedSource+"```\n"), answer(cleanSource))

			_, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithBaselineFor(func(source string) []*diagnostic.Entry {
					sources = append(sources, source)
					return nil
				}))
			require.NoError(t, err)

			require.Equal(t, []string{twiceWarnedSource, cleanSource}, sources)
		})

		t.Run("reads the baseline of each assembled source, and of no unusable answer", func(t *testing.T) {
			var sources []string
			model := llm.NewFake(answer(`{"try": 1}`), answer(`{"try": 2}`), answer(`{"try": 3}`))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3,
				repair.WithBaselineFor(func(source string) []*diagnostic.Entry {
					sources = append(sources, source)
					return nil
				}),
				repair.WithAssemble(func(text string) (string, error) {
					if text == `{"try": 1}` {
						return "", errors.New("spec 1 names a gap that the slice does not have")
					}
					return map[string]string{`{"try": 2}`: twiceWarnedSource, `{"try": 3}`: cleanSource}[text], nil
				}))
			require.NoError(t, err)

			require.True(t, outcome.Converged)
			require.Equal(t, 3, outcome.Attempts)
			require.Equal(t, []string{twiceWarnedSource, cleanSource}, sources)
		})

		t.Run("reports for each attempt, and for the last one when no answer converges, the diagnostics that its source adds to its baseline", func(t *testing.T) {
			added := withRule(oracle.Check(twiceWarnedSource, "generated.emod"), "command-past-tense")
			model := llm.NewFake(answer(twiceWarnedSource), answer(warnedSource))
			var attempts []repair.Attempt

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 2,
				repair.WithBaselineFor(func(source string) []*diagnostic.Entry {
					if source == twiceWarnedSource {
						return stateObsessionOf(source)
					}
					return nil
				}),
				repair.WithProgress(func(attempt repair.Attempt) { attempts = append(attempts, attempt) }))
			require.NoError(t, err)

			stated := oracle.Check(warnedSource, "generated.emod")
			require.Equal(t, []repair.Attempt{
				{Number: 1, MaxAttempts: 2, Diagnostics: added, Usage: llm.Usage{InputTokens: 1, OutputTokens: 1}},
				{Number: 2, MaxAttempts: 2, Diagnostics: stated, Usage: llm.Usage{InputTokens: 1, OutputTokens: 1}},
			}, attempts)
			require.False(t, outcome.Converged)
			require.Equal(t, stated, outcome.Diagnostics)
		})
	})

	t.Run("notes", func(t *testing.T) {
		t.Run("the text before the fenced block of the answer is the notes, without the spaces around it", func(t *testing.T) {
			require.Equal(t, "I assumed that the currency is an ISO code.",
				notesOf(t, "\n  I assumed that the currency is an ISO code.  \n\n```hcl\n"+cleanSource+"```\n"))
		})

		t.Run("the text after the fenced block of the answer is the notes, without the spaces around it", func(t *testing.T) {
			require.Equal(t, "Decide if a payment can change its currency.",
				notesOf(t, "```hcl\n"+cleanSource+"```\nDecide if a payment can change its currency.\n\n"))
		})

		t.Run("the text before and after the fenced block of the answer are the notes, as two paragraphs", func(t *testing.T) {
			require.Equal(t, "I assumed an ISO code.\n\nDecide on a default.",
				notesOf(t, "I assumed an ISO code.\n```hcl\n"+cleanSource+"```\nDecide on a default.\n"))
		})

		t.Run("an answer with no fenced block has empty notes, because the whole answer is the source", func(t *testing.T) {
			require.Empty(t, notesOf(t, cleanSource))
		})

		t.Run("come from the last answer", func(t *testing.T) {
			model := llm.NewFake(answer("The first try.\n```hcl\n"+unparseableSource+"```\n"), answer("I kept one slice.\n```hcl\n"+cleanSource+"```\n"))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 3)
			require.NoError(t, err)

			require.Equal(t, "I kept one slice.", outcome.Notes())
		})

		t.Run("come from the last answer of a loop that does not converge", func(t *testing.T) {
			model := llm.NewFake(answer("The first try.\n```hcl\n"+unparseableSource+"```\n"), answer("The second try.\n```hcl\n"+invalidSource+"```\n"))

			outcome, err := repair.Generate(context.Background(), model, newRequest(), 2)
			require.NoError(t, err)

			require.False(t, outcome.Converged)
			require.Equal(t, "The second try.", outcome.Notes())
		})
	})
}
