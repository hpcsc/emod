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

func lines(diff, prefix string) []string {
	var matching []string
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, prefix) {
			matching = append(matching, line)
		}
	}
	return matching
}

type failingModel struct {
	answers []llm.Response
	usage   llm.Usage
	err     error
}

func (m *failingModel) Generate(_ context.Context, _ llm.GenerateRequest) (llm.Response, error) {
	if len(m.answers) == 0 {
		return llm.Response{Usage: m.usage}, m.err
	}
	next := m.answers[0]
	m.answers = m.answers[1:]
	return next, nil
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

	t.Run("failure", func(t *testing.T) {
		t.Run("a model call that fails answers its error and the tokens of each earlier call and of the failed one", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := &failingModel{
				answers: []llm.Response{answer(fenced(pastTenseSource), 1000, 200)},
				usage:   llm.Usage{InputTokens: 300, OutputTokens: 5},
				err:     unavailable,
			}

			proposal, err := edit.Propose(context.Background(), model, llm.EffortMedium, addCurrency())

			require.ErrorIs(t, err, unavailable)
			require.Equal(t, edit.Proposal{Usage: llm.Usage{InputTokens: 1300, OutputTokens: 205}}, proposal)
		})
	})
}
