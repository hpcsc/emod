//go:build unit

package generate_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/hpcsc/emod/internal/ai/generate"
	"github.com/hpcsc/emod/internal/ai/grounding"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/stretchr/testify/require"
)

const description = "Customers email us. We classify each email, and each complaint becomes a support case for an agent."

func answer(text string, input, output int) llm.Response {
	return llm.Response{Text: text, Usage: llm.Usage{InputTokens: input, OutputTokens: output}}
}

func requestOf(t *testing.T) llm.GenerateRequest {
	t.Helper()
	model := llm.NewFake(answer(`{"questions": []}`, 1, 1), answer(`{"questions": []}`, 1, 1))
	_, err := generate.Questions(context.Background(), model, description)
	require.NoError(t, err)
	require.Len(t, model.Requests(), 1)
	return model.Requests()[0]
}

func TestQuestions(t *testing.T) {
	t.Run("request", func(t *testing.T) {
		t.Run("one call sends one request at effort medium, with the description as the one user turn", func(t *testing.T) {
			request := requestOf(t)

			require.Equal(t, llm.EffortMedium, request.Effort)
			require.Equal(t, []llm.Message{{Role: "user", Content: description}}, request.Messages)
		})

		t.Run("the system prompt lists each of the seven topics at the start of a line", func(t *testing.T) {
			request := requestOf(t)

			for _, topic := range []string{"actors", "outcomes", "boundaries", "order", "failures", "external-systems", "consistency"} {
				require.Regexp(t, `(?m)^\W*`+topic+`\b`, request.System)
			}
		})

		t.Run("the system prompt holds no grounding of emod and not the description", func(t *testing.T) {
			request := requestOf(t)

			require.NotEmpty(t, request.System)
			require.NotContains(t, request.System, grounding.Text())
			require.NotContains(t, request.System, description)
		})
	})

	t.Run("questions", func(t *testing.T) {
		t.Run("an answer of three questions gives them numbered from 1 in the order of the answer, with their choices lettered from A, and the tokens of the call", func(t *testing.T) {
			model := llm.NewFake(answer(`{"questions": [
				{"topic": "external-systems", "text": "How does an email reach the system?", "choices": ["The mail provider sends each email", "A person forwards each email", "An agent copies each email"]},
				{"topic": "order", "text": "Does a person check a classification before the system acts on it?", "choices": ["Yes, an agent approves each one", "No, the system acts at once", "Only for a complaint", "Only for an email from a new customer"]},
				{"topic": "boundaries", "text": "Who works a support case after it opens?", "choices": ["The case system of the support team", "This model, with its own slices"]}
			]}`, 1200, 340))

			got, err := generate.Questions(context.Background(), model, description)
			require.NoError(t, err)

			require.Equal(t, generate.Questionnaire{
				Questions: []generate.Question{
					{Number: 1, Topic: "external-systems", Text: "How does an email reach the system?", Choices: []generate.Choice{
						{Letter: "A", Text: "The mail provider sends each email"},
						{Letter: "B", Text: "A person forwards each email"},
						{Letter: "C", Text: "An agent copies each email"},
					}},
					{Number: 2, Topic: "order", Text: "Does a person check a classification before the system acts on it?", Choices: []generate.Choice{
						{Letter: "A", Text: "Yes, an agent approves each one"},
						{Letter: "B", Text: "No, the system acts at once"},
						{Letter: "C", Text: "Only for a complaint"},
						{Letter: "D", Text: "Only for an email from a new customer"},
					}},
					{Number: 3, Topic: "boundaries", Text: "Who works a support case after it opens?", Choices: []generate.Choice{
						{Letter: "A", Text: "The case system of the support team"},
						{Letter: "B", Text: "This model, with its own slices"},
					}},
				},
				Usage: llm.Usage{InputTokens: 1200, OutputTokens: 340},
			}, got)
		})

		t.Run("an answer with no question gives an empty list of questions and the tokens of the call", func(t *testing.T) {
			model := llm.NewFake(answer(`{"questions": []}`, 900, 12))

			got, err := generate.Questions(context.Background(), model, description)
			require.NoError(t, err)

			require.Equal(t, generate.Questionnaire{Questions: []generate.Question{}, Usage: llm.Usage{InputTokens: 900, OutputTokens: 12}}, got)
		})
	})

	t.Run("failures", func(t *testing.T) {
		t.Run("a model that fails gives its error, the tokens of the call and no questions", func(t *testing.T) {
			unavailable := errors.New("the provider is unavailable")
			model := llm.NewBroken().WithError(unavailable).WithUsage(llm.Usage{InputTokens: 300, OutputTokens: 5})

			got, err := generate.Questions(context.Background(), model, description)

			require.ErrorIs(t, err, unavailable)
			require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 300, OutputTokens: 5}}, got)
		})

		t.Run("an answer that is not JSON gives an error, the tokens of the call and no questions", func(t *testing.T) {
			model := llm.NewFake(answer("1. How does an email reach the system?", 700, 20))

			got, err := generate.Questions(context.Background(), model, description)

			require.Error(t, err)
			require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 700, OutputTokens: 20}}, got)
		})

		t.Run("a call that the caller cancels before the model answers gives the cancel and no questions", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				answered := make(chan struct {
					questionnaire generate.Questionnaire
					err           error
				}, 1)
				go func() {
					questionnaire, err := generate.Questions(ctx, llm.NewUnresponsive(), description)
					answered <- struct {
						questionnaire generate.Questionnaire
						err           error
					}{questionnaire, err}
				}()
				synctest.Wait()

				cancel()
				got := <-answered

				require.ErrorIs(t, got.err, context.Canceled)
				require.Equal(t, generate.Questionnaire{}, got.questionnaire)
			})
		})
	})
}
