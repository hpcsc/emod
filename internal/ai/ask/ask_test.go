//go:build unit

package ask_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hpcsc/emod/examples"
	"github.com/hpcsc/emod/internal/ai/ask"
	"github.com/hpcsc/emod/internal/ai/grounding"
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/pipeline"
	"github.com/hpcsc/emod/internal/query"
	"github.com/hpcsc/emod/internal/test"
	"github.com/stretchr/testify/require"
)

const hotelFile = "hotel.emod"

func hotel(t *testing.T) string {
	t.Helper()
	for _, example := range examples.All() {
		if example.Name == "specs_hotel" {
			return example.Source
		}
	}
	require.FailNow(t, "the example specs_hotel is missing")
	return ""
}

func parsed(t *testing.T, source string) *ast.Model {
	t.Helper()
	model, diagnostics := oracle.Parse(source, hotelFile)
	require.Empty(t, diagnostics)
	return model
}

func answer(text string, input, output int) llm.Response {
	return llm.Response{Text: text, Usage: llm.Usage{InputTokens: input, OutputTokens: output}}
}

func userTurnOf(t *testing.T, source, question string) string {
	t.Helper()
	model := llm.NewFake(answer("An answer.", 1, 1))
	_, err := ask.Question(context.Background(), model, llm.EffortMedium, ask.Request{Question: question, Source: source, Filename: hotelFile})
	require.NoError(t, err)
	require.Len(t, model.Requests(), 1)
	return model.Requests()[0].Messages[0].Content
}

func jsonOf(t *testing.T, answer any, err error) string {
	t.Helper()
	require.NoError(t, err)
	encoded, err := json.Marshal(answer)
	require.NoError(t, err)
	return string(encoded)
}

func referencesOf(t *testing.T, model *ast.Model, name string, kind query.Kind) string {
	t.Helper()
	references, err := query.References(model, name, kind)
	return jsonOf(t, references, err)
}

func traceOf(t *testing.T, model *ast.Model, name string, options query.TraceOptions) string {
	t.Helper()
	tree, err := query.Trace(model, name, options)
	return jsonOf(t, tree, err)
}

func TestQuestion(t *testing.T) {
	t.Run("facts", func(t *testing.T) {
		t.Run("a question that names an event holds the references of the event and what follows from it and what leads to it, as emod prints them in JSON", func(t *testing.T) {
			source := hotel(t)
			model := parsed(t, source)

			content := userTurnOf(t, source, "What reads RoomHeld?")

			require.Contains(t, content, referencesOf(t, model, "RoomHeld", query.KindEvent))
			require.Contains(t, content, traceOf(t, model, "RoomHeld", query.TraceOptions{Kind: query.KindEvent}))
			require.Contains(t, content, traceOf(t, model, "RoomHeld", query.TraceOptions{Kind: query.KindEvent, Upstream: true}))
		})

		t.Run("a question holds no fact of an element that it does not name", func(t *testing.T) {
			source := hotel(t)
			model := parsed(t, source)

			content := userTurnOf(t, source, "What reads RoomHeld?")

			require.NotContains(t, content, traceOf(t, model, "ReserveRoom", query.TraceOptions{Kind: query.KindCommand}))
		})

		t.Run("a question that names an automation holds both trees of the automation and no references, which emod gives for no automation", func(t *testing.T) {
			source := hotel(t)
			model := parsed(t, source)
			_, referencesErr := query.References(model, "ExpiredHoldReleaser", query.KindAutomation)
			require.Error(t, referencesErr)

			content := userTurnOf(t, source, "When does ExpiredHoldReleaser run?")

			require.Contains(t, content, traceOf(t, model, "ExpiredHoldReleaser", query.TraceOptions{Kind: query.KindAutomation}))
			require.Contains(t, content, traceOf(t, model, "ExpiredHoldReleaser", query.TraceOptions{Kind: query.KindAutomation, Upstream: true}))
			require.NotContains(t, content, referencesErr.Error())
		})

		t.Run("a question about the paths between two names holds what follows from the first and what leads to the second", func(t *testing.T) {
			source := hotel(t)
			model := parsed(t, source)

			content := userTurnOf(t, source, "What are the paths from HoldRoom to HoldReleased?")

			require.Contains(t, content, traceOf(t, model, "HoldRoom", query.TraceOptions{Kind: query.KindCommand}))
			require.Contains(t, content, traceOf(t, model, "HoldReleased", query.TraceOptions{Kind: query.KindEvent, Upstream: true}))
		})

		t.Run("a name that the model declares as two kinds gets the facts of each kind", func(t *testing.T) {
			source := `screen "CheckIn" {
}

context "Desk" {
  slice "Check In" {
    shows {
      screen  = CheckIn
      command = CheckIn
    }

    command "CheckIn" {
    }
  }
}
`
			model := parsed(t, source)

			content := userTurnOf(t, source, "What does CheckIn do?")

			require.Contains(t, content, referencesOf(t, model, "CheckIn", query.KindScreen))
			require.Contains(t, content, referencesOf(t, model, "CheckIn", query.KindCommand))
			require.Contains(t, content, traceOf(t, model, "CheckIn", query.TraceOptions{Kind: query.KindScreen}))
			require.Contains(t, content, traceOf(t, model, "CheckIn", query.TraceOptions{Kind: query.KindScreen, Upstream: true}))
			require.Contains(t, content, traceOf(t, model, "CheckIn", query.TraceOptions{Kind: query.KindCommand}))
			require.Contains(t, content, traceOf(t, model, "CheckIn", query.TraceOptions{Kind: query.KindCommand, Upstream: true}))
		})

		t.Run("a name that the question holds inside a longer word and then as a whole word gets its facts", func(t *testing.T) {
			source := hotel(t)
			model := parsed(t, source)

			content := userTurnOf(t, source, "Is RoomHeldLate the same as RoomHeld?")

			require.Contains(t, content, traceOf(t, model, "RoomHeld", query.TraceOptions{Kind: query.KindEvent}))
		})

		t.Run("a question that holds a name only inside a longer word or in another case holds no line that a question with no name does not hold", func(t *testing.T) {
			source := hotel(t)
			question := "What reads LateRoomHeld, RoomHeldLate, RoomHeld2, RoomHeld_old, roomheld, ROOMHELD or room held?"

			withWords := userTurnOf(t, source, question)
			withNoName := strings.Split(userTurnOf(t, source, "What reads it?"), "\n")

			questionLines := strings.Split(question, "\n")
			for _, line := range strings.Split(withWords, "\n") {
				require.True(t, slices.Contains(withNoName, line) || slices.Contains(questionLines, line), "the user turn holds the line %q", line)
			}
		})

		t.Run("a name at the start and at the end of a question gets its facts once", func(t *testing.T) {
			source := hotel(t)
			model := parsed(t, source)

			content := userTurnOf(t, source, "RoomHeld comes before what? And what comes before RoomHeld")

			require.Equal(t, 1, strings.Count(content, traceOf(t, model, "RoomHeld", query.TraceOptions{Kind: query.KindEvent})))
			require.Equal(t, 1, strings.Count(content, traceOf(t, model, "RoomHeld", query.TraceOptions{Kind: query.KindEvent, Upstream: true})))
		})

		t.Run("a query that answers an error gives the message of the error as the fact", func(t *testing.T) {
			source := `context "Stays" {
  invariants {
    Open = "The hotel takes stays only while it is open"
  }

  aggregate "Room" {
    invariants {
      Open = "A room takes stays only while it is open"
    }
  }
}
`
			model := parsed(t, source)
			_, traceErr := query.Trace(model, "Open", query.TraceOptions{Kind: query.KindInvariant})
			var ambiguous *query.AmbiguousNameError
			require.True(t, errors.As(traceErr, &ambiguous))

			content := userTurnOf(t, source, "What does Open refuse?")

			require.Contains(t, content, traceErr.Error())
			require.Contains(t, content, referencesOf(t, model, "Open", query.KindInvariant))
		})
	})

	t.Run("prompt", func(t *testing.T) {
		t.Run("the user turn holds the JSON export of the source with its diagnostics, the source and the question", func(t *testing.T) {
			source := strings.ReplaceAll(test.BillingPayments, "PaymentTaken", "PaymentUpdated")
			export, err := pipeline.RunPipelineExportJSON(source, hotelFile)
			require.NoError(t, err)
			require.Contains(t, string(export), "state-obsession")

			content := userTurnOf(t, source, "Which events does TakePayment produce?")

			require.Contains(t, content, string(export))
			require.Contains(t, content, source)
			require.Contains(t, content, "Which events does TakePayment produce?")
		})

		t.Run("the user turn holds the source and the question when the JSON export of the source fails", func(t *testing.T) {
			source := strings.Replace(test.BillingPayments, "      flow = <<-FLOW", `      spec "takes a payment" {
        when = TakePayment({ amount = -007 })
        then = [PaymentTaken({ amount = -007 })]
      }

      flow = <<-FLOW`, 1)
			_, err := pipeline.RunPipelineExportJSON(source, hotelFile)
			require.Error(t, err)

			content := userTurnOf(t, source, "Which events does TakePayment produce?")

			require.Contains(t, content, source)
			require.Contains(t, content, "Which events does TakePayment produce?")
		})

		t.Run("one request goes to the model, with the effort given and a system prompt that holds no grounding of a change by instruction", func(t *testing.T) {
			model := llm.NewFake(answer("An answer.", 1, 1), answer("A second answer.", 1, 1))

			_, err := ask.Question(context.Background(), model, llm.EffortHigh, ask.Request{Question: "What reads RoomHeld?", Source: hotel(t), Filename: hotelFile})
			require.NoError(t, err)

			require.Len(t, model.Requests(), 1)
			request := model.Requests()[0]
			require.Equal(t, llm.EffortHigh, request.Effort)
			require.NotEmpty(t, request.System)
			require.NotContains(t, request.System, grounding.Text())
			require.Len(t, request.Messages, 1)
			require.Equal(t, "user", request.Messages[0].Role)
		})
	})

	t.Run("answer", func(t *testing.T) {
		t.Run("the answer holds the text of the model as one part and the tokens of the call", func(t *testing.T) {
			model := llm.NewFake(answer("Nothing reads it yet.\nAsk again later.", 1200, 80))

			got, err := ask.Question(context.Background(), model, llm.EffortMedium, ask.Request{Question: "What reads it?", Source: hotel(t), Filename: hotelFile})
			require.NoError(t, err)

			require.Equal(t, ask.Answer{
				Parts: []ask.Part{{Text: "Nothing reads it yet.\nAsk again later."}},
				Usage: llm.Usage{InputTokens: 1200, OutputTokens: 80},
			}, got)
		})

		t.Run("a model call that fails answers its error and its tokens", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewBroken().WithError(unavailable).WithUsage(llm.Usage{InputTokens: 300, OutputTokens: 5})

			got, err := ask.Question(context.Background(), model, llm.EffortMedium, ask.Request{Question: "What reads RoomHeld?", Source: hotel(t), Filename: hotelFile})

			require.ErrorIs(t, err, unavailable)
			require.Equal(t, ask.Answer{Usage: llm.Usage{InputTokens: 300, OutputTokens: 5}}, got)
		})
	})
}
