//go:build unit

package edit_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hpcsc/emod/internal/ai/edit"
	"github.com/hpcsc/emod/internal/ai/grounding"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/pipeline"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

const filename = "billing.emod"

var (
	cleanSource    = test.BillingPayments
	currencySource = strings.Replace(test.BillingPayments, `      event "PaymentTaken" {
        fields {
          amount = required(int)
`, `      event "PaymentTaken" {
        fields {
          amount = required(int)
          currency = required(string)
`, 1)
	warnedSource         = strings.ReplaceAll(test.BillingPayments, "PaymentTaken", "PaymentUpdated")
	warnedCurrencySource = strings.ReplaceAll(currencySource, "PaymentTaken", "PaymentUpdated")
	pastTenseSource      = strings.ReplaceAll(test.BillingPayments, "TakePayment", "PaymentProcessed")
)

func voidedSource(name string) string {
	return strings.Replace(test.BillingPayments, "        command -> event:    TakePayment -> PaymentTaken\n",
		"        command -> event:    TakePayment -> PaymentTaken\n        command -> event:    TakePayment -> "+name+"\n", 1)
}

func fenced(source string) string {
	return "```hcl\n" + source + "```\n"
}

func answer(text string, input, output int) llm.Response {
	return llm.Response{Text: text, Usage: llm.Usage{InputTokens: input, OutputTokens: output}}
}

func addCurrency() edit.Request {
	return edit.Request{Instruction: "Add the currency of the payment.", Source: cleanSource, Filename: filename}
}

const extendHoldSliceWithSpecs = `    slice "Extend a Hold" {
      command "ExtendHold" {
        description = "Guest keeps a held room for one more day"

        fields {
          holdId = required(string)
        }
      }

      event "HoldExtended" {
        type = "com.hotel.reservations.hold-extended"

        fields {
          holdId     = required(string)
          roomId     = required(string)
          extendedAt = required(timestamp)
        }
      }

      flow = <<-FLOW
        command -> event:    ExtendHold -> HoldExtended
        command -> rejected: ExtendHold -> HoldExtendedOnce
      FLOW

      spec "extends an outstanding hold" {
        given = [RoomHeld({ holdId = "H-3391" })]
        when  = ExtendHold({ holdId = "H-3391" })
        then  = [HoldExtended({ holdId = "H-3391", roomId = "204", extendedAt = "2026-07-31T09:00:00Z" })]
      }

      spec "refuses a second extension" {
        given = [RoomHeld({ holdId = "H-3391" }), HoldExtended({ holdId = "H-3391" })]
        when  = ExtendHold({ holdId = "H-3391" })
        then  = rejected(HoldExtendedOnce)
      }
    }

`

func hotelWithHoldExtensionAndSpecs(t *testing.T) string {
	t.Helper()
	extended := replaced(t, hotel(t), "      HoldReleasedOnce          = \"A hold is released exactly once\"\n",
		"      HoldReleasedOnce          = \"A hold is released exactly once\"\n"+holdExtendedOnce)
	return replaced(t, extended, `    slice "Release Hold" {`, extendHoldSliceWithSpecs+`    slice "Release Hold" {`)
}

func extendHold(t *testing.T, focus *edit.Focus) edit.Request {
	return edit.Request{Instruction: "A guest can extend a hold once, by one more day.", Source: hotel(t), Filename: "hotel.emod", Focus: focus}
}

func lines(diff, prefix string) []string {
	var matching []string
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, prefix) {
			matching = append(matching, line)
		}
	}
	return matching
}

func TestPropose(t *testing.T) {
	t.Run("proposal", func(t *testing.T) {
		t.Run("an answer that passes the check for a source with no diagnostics is the proposal", func(t *testing.T) {
			require.Empty(t, oracle.Check(currencySource, filename))
			model := llm.NewFake(answer(fenced(currencySource), 1200, 300))

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency())
			require.NoError(t, err)

			require.Equal(t, currencySource, proposal.Source)
			require.True(t, proposal.Converged)
			require.Equal(t, 1, proposal.Attempts)
			require.Empty(t, proposal.Added)
			require.Empty(t, proposal.Removed)
			require.Equal(t, []string{"+          currency = required(string)"}, lines(proposal.Diff, "+"))
			require.Empty(t, lines(proposal.Diff, "-"))
			require.Equal(t, llm.Usage{InputTokens: 1200, OutputTokens: 300}, proposal.Usage)
		})

		t.Run("an answer that keeps a diagnostic that the source already has converges at attempt 1 with no added diagnostic", func(t *testing.T) {
			require.NotEmpty(t, oracle.Check(warnedSource, filename))
			model := llm.NewFake(answer(fenced(warnedCurrencySource), 1, 1))

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium,
				edit.Request{Instruction: "Add the currency of the payment.", Source: warnedSource, Filename: filename})
			require.NoError(t, err)

			require.True(t, proposal.Converged)
			require.Equal(t, 1, proposal.Attempts)
			require.Empty(t, proposal.Added)
			require.Empty(t, proposal.Removed)
		})

		t.Run("an answer that adds a warning goes back to the model, and the next answer that removes it converges at attempt 2", func(t *testing.T) {
			warnings := oracle.Check(pastTenseSource, filename)
			require.Len(t, warnings, 1)
			model := llm.NewFake(answer(fenced(pastTenseSource), 1000, 200), answer(fenced(currencySource), 1400, 250))

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency())
			require.NoError(t, err)

			require.True(t, proposal.Converged)
			require.Equal(t, 2, proposal.Attempts)
			require.Equal(t, currencySource, proposal.Source)
			require.Empty(t, proposal.Added)
			require.Equal(t, llm.Usage{InputTokens: 2400, OutputTokens: 450}, proposal.Usage)
			second := model.Requests()[1].Messages
			require.Contains(t, second[len(second)-1].Content, warnings[0].Message)
		})

		t.Run("four answers that each add an error answer a proposal that did not converge, with the error of the fourth as added", func(t *testing.T) {
			fourth := voidedSource("PaymentVoidedFour")
			added := oracle.Check(fourth, filename)
			require.Len(t, added, 1)
			require.Equal(t, diagnostic.Error, added[0].Severity)
			model := llm.NewFake(
				answer(fenced(voidedSource("PaymentVoidedOne")), 1, 1),
				answer(fenced(voidedSource("PaymentVoidedTwo")), 1, 1),
				answer(fenced(voidedSource("PaymentVoidedThree")), 1, 1),
				answer(fenced(fourth), 1, 1),
				answer(fenced(currencySource), 1, 1),
			)

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency())
			require.NoError(t, err)

			require.False(t, proposal.Converged)
			require.Equal(t, 4, proposal.Attempts)
			require.Equal(t, fourth, proposal.Source)
			require.Equal(t, added, proposal.Added)
			require.Empty(t, proposal.Removed)
			require.Len(t, model.Requests(), 4)
		})

		t.Run("four answers that each add two warnings answer both warnings of the fourth as added", func(t *testing.T) {
			twiceWarned := strings.ReplaceAll(pastTenseSource, "PaymentTaken", "PaymentUpdated")
			added := oracle.Check(twiceWarned, filename)
			require.Len(t, added, 2)
			model := llm.NewFake(
				answer(fenced(twiceWarned), 1, 1),
				answer(fenced(twiceWarned), 1, 1),
				answer(fenced(twiceWarned), 1, 1),
				answer(fenced(twiceWarned), 1, 1),
			)

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency())
			require.NoError(t, err)

			require.False(t, proposal.Converged)
			require.Equal(t, added, proposal.Added)
		})

		t.Run("four answers that hold no source answer a proposal that did not converge, with the error that the answer holds no source as added and no diagnostic as removed", func(t *testing.T) {
			require.NotEmpty(t, oracle.Check(warnedSource, filename))
			empty := answer("I could not do it.\n```hcl\n```\n", 1, 1)
			model := llm.NewFake(empty, empty, empty, empty)

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium,
				edit.Request{Instruction: "Add the currency of the payment.", Source: warnedSource, Filename: filename})
			require.NoError(t, err)

			require.False(t, proposal.Converged)
			require.Equal(t, 4, proposal.Attempts)
			require.Empty(t, proposal.Source)
			require.Equal(t, []*diagnostic.Entry{{
				Filename: filename,
				Line:     1,
				Message:  "the answer holds no emod source",
				Severity: diagnostic.Error,
			}}, proposal.Added)
			require.Empty(t, proposal.Removed)
		})

		t.Run("an answer that removes a diagnostic of the source answers that diagnostic as removed", func(t *testing.T) {
			baseline := oracle.Check(warnedSource, filename)
			require.Len(t, baseline, 1)
			model := llm.NewFake(answer(fenced(currencySource), 1, 1))

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium,
				edit.Request{Instruction: "Add the currency of the payment.", Source: warnedSource, Filename: filename})
			require.NoError(t, err)

			require.True(t, proposal.Converged)
			require.Empty(t, proposal.Added)
			require.Equal(t, baseline, proposal.Removed)
		})
	})

	t.Run("changes", func(t *testing.T) {
		t.Run("a proposal that adds the invariant HoldExtendedOnce and the slice Extend a Hold, with RoomHeld as the focus, lists both as added and in focus", func(t *testing.T) {
			proposed := hotelWithHoldExtensionAndSpecs(t)
			require.Empty(t, oracle.Check(proposed, "hotel.emod"))
			model := llm.NewFake(answer(fenced(proposed), 1, 1))

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, extendHold(t, &edit.Focus{Kind: "event", Name: "RoomHeld"}))
			require.NoError(t, err)

			require.Equal(t, []edit.Change{
				inFocus("added", "invariant", "HoldExtendedOnce"),
				inFocus("added", "slice", "Extend a Hold"),
				inFocus("added", "command", "ExtendHold"),
				inFocus("added", "event", "HoldExtended"),
				inFocus("added", "spec", "extends an outstanding hold"),
				inFocus("added", "spec", "refuses a second extension"),
			}, proposal.Changes)
		})

		t.Run("a proposal that also changes the screen ReservationForm, with RoomHeld as the focus, marks the screen outside the focus", func(t *testing.T) {
			proposed := replaced(t, hotelWithHoldExtensionAndSpecs(t), "screen \"ReservationForm\" {\n}\n", "screen \"ReservationForm\" {\n  description = \"Books a room\"\n}\n")
			require.Empty(t, oracle.Check(proposed, "hotel.emod"))
			model := llm.NewFake(answer(fenced(proposed), 1, 1))

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, extendHold(t, &edit.Focus{Kind: "event", Name: "RoomHeld"}))
			require.NoError(t, err)

			require.Equal(t, []edit.Change{
				outside("changed", "screen", "ReservationForm"),
				inFocus("added", "invariant", "HoldExtendedOnce"),
				inFocus("added", "slice", "Extend a Hold"),
				inFocus("added", "command", "ExtendHold"),
				inFocus("added", "event", "HoldExtended"),
				inFocus("added", "spec", "extends an outstanding hold"),
				inFocus("added", "spec", "refuses a second extension"),
			}, proposal.Changes)
		})

		t.Run("a proposal whose source equals the sent source lists no change", func(t *testing.T) {
			model := llm.NewFake(answer(fenced(hotel(t)), 1, 1))

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, extendHold(t, &edit.Focus{Kind: "event", Name: "RoomHeld"}))
			require.NoError(t, err)

			require.True(t, proposal.Converged)
			require.Empty(t, proposal.Changes)
		})
	})

	t.Run("notes", func(t *testing.T) {
		t.Run("an answer with no text outside its fenced block has empty notes", func(t *testing.T) {
			model := llm.NewFake(answer("\n"+fenced(currencySource)+"\n", 1, 1))

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency())
			require.NoError(t, err)

			require.Empty(t, proposal.Notes)
		})

		t.Run("an answer with no fenced block has empty notes", func(t *testing.T) {
			model := llm.NewFake(answer(currencySource, 1, 1))

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency())
			require.NoError(t, err)

			require.Equal(t, currencySource, proposal.Source)
			require.Empty(t, proposal.Notes)
		})

		t.Run("the notes come from the last answer", func(t *testing.T) {
			model := llm.NewFake(
				answer("I renamed the command.\n"+fenced(pastTenseSource), 1, 1),
				answer("I kept the command name.\n"+fenced(currencySource), 1, 1),
			)

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency())
			require.NoError(t, err)

			require.Equal(t, "I kept the command name.", proposal.Notes)
		})
	})

	t.Run("prompt", func(t *testing.T) {
		t.Run("the system prompt holds the grounding", func(t *testing.T) {
			model := llm.NewFake(answer(fenced(currencySource), 1, 1))

			_, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency())
			require.NoError(t, err)

			require.Contains(t, model.Requests()[0].System, grounding.Text())
		})

		t.Run("the user turn holds the JSON export of the source with its diagnostics, the source and the instruction", func(t *testing.T) {
			export, err := pipeline.RunPipelineExportJSON(warnedSource, filename)
			require.NoError(t, err)
			require.Contains(t, string(export), "state-obsession")
			model := llm.NewFake(answer(fenced(warnedCurrencySource), 1, 1))

			_, err = edit.Propose(context.Background(), model, llm.EffortMedium,
				edit.Request{Instruction: "Add the currency of the payment.", Source: warnedSource, Filename: filename})
			require.NoError(t, err)

			messages := model.Requests()[0].Messages
			require.Len(t, messages, 1)
			require.Equal(t, "user", messages[0].Role)
			require.Contains(t, messages[0].Content, string(export))
			require.Contains(t, messages[0].Content, warnedSource)
			require.Contains(t, messages[0].Content, "Add the currency of the payment.")
		})

		t.Run("the user turn holds the source and the instruction when the JSON export of the source fails", func(t *testing.T) {
			source := strings.Replace(cleanSource, "      flow = <<-FLOW", `      spec "takes a payment" {
        when = TakePayment({ amount = -007 })
        then = [PaymentTaken({ amount = -007 })]
      }

      flow = <<-FLOW`, 1)
			_, err := pipeline.RunPipelineExportJSON(source, filename)
			require.Error(t, err)
			model := llm.NewFake(answer(fenced(source), 1, 1))

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium,
				edit.Request{Instruction: "Add the currency of the payment.", Source: source, Filename: filename})
			require.NoError(t, err)

			require.True(t, proposal.Converged)
			content := model.Requests()[0].Messages[0].Content
			require.Contains(t, content, source)
			require.Contains(t, content, "Add the currency of the payment.")
		})

		t.Run("with a focus, the user turn names the kind and the name of the focus", func(t *testing.T) {
			unfocused := llm.NewFake(answer(fenced(hotel(t)), 1, 1))
			_, err := edit.Propose(context.Background(), unfocused, llm.EffortMedium, extendHold(t, nil))
			require.NoError(t, err)
			focused := llm.NewFake(answer(fenced(hotel(t)), 1, 1))
			_, err = edit.Propose(context.Background(), focused, llm.EffortMedium, extendHold(t, &edit.Focus{Kind: "event", Name: "RoomHeld"}))
			require.NoError(t, err)

			without := unfocused.Requests()[0].Messages[0].Content
			with := focused.Requests()[0].Messages[0].Content
			require.Greater(t, strings.Count(with, "RoomHeld"), strings.Count(without, "RoomHeld"))
			require.Greater(t, strings.Count(with, "event"), strings.Count(without, "event"))
		})

		t.Run("with no focus, the user turn holds no line that the user turn with a focus does not hold", func(t *testing.T) {
			unfocused := llm.NewFake(answer(fenced(hotel(t)), 1, 1))
			_, err := edit.Propose(context.Background(), unfocused, llm.EffortMedium, extendHold(t, nil))
			require.NoError(t, err)
			focused := llm.NewFake(answer(fenced(hotel(t)), 1, 1))
			_, err = edit.Propose(context.Background(), focused, llm.EffortMedium, extendHold(t, &edit.Focus{Kind: "event", Name: "RoomHeld"}))
			require.NoError(t, err)

			withFocus := strings.Split(focused.Requests()[0].Messages[0].Content, "\n")
			for _, line := range strings.Split(unfocused.Requests()[0].Messages[0].Content, "\n") {
				require.Contains(t, withFocus, line)
			}
		})

		t.Run("each request to the model has the effort given", func(t *testing.T) {
			model := llm.NewFake(answer(fenced(pastTenseSource), 1, 1), answer(fenced(currencySource), 1, 1))

			_, err := edit.Propose(context.Background(), model, llm.EffortHigh, addCurrency())
			require.NoError(t, err)

			require.Len(t, model.Requests(), 2)
			for _, request := range model.Requests() {
				require.Equal(t, llm.EffortHigh, request.Effort)
			}
		})
	})

	t.Run("progress", func(t *testing.T) {
		t.Run("an answer that adds a warning, then an answer that passes, report attempt 1 of 4 with the warning before the second request, then attempt 2 of 4 with no diagnostic", func(t *testing.T) {
			warnings := oracle.Check(pastTenseSource, filename)
			require.Len(t, warnings, 1)
			model := llm.NewFake(answer(fenced(pastTenseSource), 1000, 200), answer(fenced(currencySource), 1400, 250))
			type reported struct {
				attempt       edit.Attempt
				requestsSoFar int
			}
			var reports []reported

			_, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency(),
				edit.WithProgress(func(attempt edit.Attempt) {
					reports = append(reports, reported{attempt: attempt, requestsSoFar: len(model.Requests())})
				}))
			require.NoError(t, err)

			require.Equal(t, []reported{
				{attempt: edit.Attempt{Number: 1, MaxAttempts: 4, Added: warnings}, requestsSoFar: 1},
				{attempt: edit.Attempt{Number: 2, MaxAttempts: 4}, requestsSoFar: 2},
			}, reports)
		})

		t.Run("an answer that keeps a finding of the source before the change reports its attempt with no diagnostic", func(t *testing.T) {
			require.NotEmpty(t, oracle.Check(warnedCurrencySource, filename))
			model := llm.NewFake(answer(fenced(warnedCurrencySource), 700, 90))
			var attempts []edit.Attempt

			_, err := edit.Propose(context.Background(), model, llm.EffortMedium,
				edit.Request{Instruction: "Add the currency of the payment.", Source: warnedSource, Filename: filename},
				edit.WithProgress(func(attempt edit.Attempt) { attempts = append(attempts, attempt) }))
			require.NoError(t, err)

			require.Equal(t, []edit.Attempt{
				{Number: 1, MaxAttempts: 4},
			}, attempts)
		})

		t.Run("a model call that fails reports no attempt for that call", func(t *testing.T) {
			warnings := oracle.Check(pastTenseSource, filename)
			model := llm.NewFake(answer(fenced(pastTenseSource), 1000, 200)).WithError(errors.New("the provider is unavailable"))
			var attempts []edit.Attempt

			_, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency(),
				edit.WithProgress(func(attempt edit.Attempt) { attempts = append(attempts, attempt) }))
			require.Error(t, err)

			require.Equal(t, []edit.Attempt{
				{Number: 1, MaxAttempts: 4, Added: warnings},
			}, attempts)
		})
	})

	t.Run("failure", func(t *testing.T) {
		t.Run("a model call that fails answers its error and the tokens of each earlier call and of the failed one", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewFake(answer(fenced(pastTenseSource), 1000, 200)).WithError(unavailable).WithUsage(llm.Usage{InputTokens: 300, OutputTokens: 5})

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency())

			require.ErrorIs(t, err, unavailable)
			require.Equal(t, edit.Proposal{Usage: llm.Usage{InputTokens: 1300, OutputTokens: 205}}, proposal)
		})
	})
}
