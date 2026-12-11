//go:build unit

package generate_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/hpcsc/emod/internal/ai/generate"
	"github.com/hpcsc/emod/internal/ai/grounding"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/schema"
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

func schemaOf(t *testing.T) *schema.Output {
	t.Helper()
	output, err := schema.Parse(requestOf(t).Schema)
	require.NoError(t, err)
	return output
}

func nodesOf(node any) []map[string]any {
	var nodes []map[string]any
	switch value := node.(type) {
	case map[string]any:
		nodes = append(nodes, value)
		for _, child := range value {
			nodes = append(nodes, nodesOf(child)...)
		}
	case []any:
		for _, child := range value {
			nodes = append(nodes, nodesOf(child)...)
		}
	}
	return nodes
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

	t.Run("schema", func(t *testing.T) {
		t.Run("a well-formed answer of three questions passes the schema", func(t *testing.T) {
			err := schemaOf(t).Check(`{"questions": [
				{"topic": "external-systems", "text": "How does an email reach the system?", "choices": ["The mail provider sends each email", "A person forwards each email"]},
				{"topic": "order", "text": "Does a person check a classification first?", "choices": []},
				{"topic": "consistency", "text": "Can an agent hold more than five open cases at one time?", "choices": ["No, at most five", "Yes, with no limit", "Only a senior agent"]}
			]}`)

			require.NoError(t, err)
		})

		t.Run("an answer that breaks the form fails the schema", func(t *testing.T) {
			for name, text := range map[string]string{
				"a topic outside the list":             `{"questions": [{"topic": "pricing", "text": "Does a support case cost money?", "choices": []}]}`,
				"a key outside the form at the top":    `{"questions": [], "notes": "The description is clear."}`,
				"a key outside the form on a question": `{"questions": [{"topic": "actors", "text": "Who classifies an email?", "choices": [], "why": "The description names no role."}]}`,
				"no list of questions":                 `{}`,
				"a question with no text":              `{"questions": [{"topic": "actors", "choices": []}]}`,
				"a question with no list of choices":   `{"questions": [{"topic": "actors", "text": "Who classifies an email?"}]}`,
				"a text that is not a string":          `{"questions": [{"topic": "actors", "text": 7, "choices": []}]}`,
				"a choice that is not a string":        `{"questions": [{"topic": "actors", "text": "Who classifies an email?", "choices": [1, 2]}]}`,
			} {
				require.Error(t, schemaOf(t).Check(text), name)
			}
		})

		t.Run("the topics of the schema are the seven topics of the story", func(t *testing.T) {
			var enums [][]any
			for _, node := range nodesOf(schemaOf(t).Document()) {
				if enum, ok := node["enum"].([]any); ok {
					enums = append(enums, enum)
				}
			}

			require.Len(t, enums, 1)
			require.ElementsMatch(t, []any{"actors", "outcomes", "boundaries", "order", "failures", "external-systems", "consistency"}, enums[0])
		})

		t.Run("each object of the schema allows no other property and requires each property that it lists", func(t *testing.T) {
			var objects []map[string]any
			for _, node := range nodesOf(schemaOf(t).Document()) {
				if node["type"] == "object" {
					objects = append(objects, node)
				}
			}

			require.Len(t, objects, 2)
			for _, object := range objects {
				properties, ok := object["properties"].(map[string]any)
				require.True(t, ok, "the object %v lists no properties", object)
				names := make([]any, 0, len(properties))
				for name := range properties {
					names = append(names, name)
				}
				require.Equal(t, false, object["additionalProperties"])
				require.ElementsMatch(t, names, object["required"])
			}
		})

		t.Run("the schema holds no length keyword and no numeric bound, which the Anthropic structured output refuses", func(t *testing.T) {
			nodes := nodesOf(schemaOf(t).Document())

			require.True(t, slices.ContainsFunc(nodes, func(node map[string]any) bool { return node["enum"] != nil }), "the walk does not reach the topic of a question")
			for _, node := range nodes {
				for _, keyword := range []string{"maxItems", "minItems", "maxLength", "minLength", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"} {
					require.NotContains(t, node, keyword)
				}
			}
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

	t.Run("form", func(t *testing.T) {
		t.Run("an answer of exactly seven questions, one with four choices and one with no choice, gives its questions", func(t *testing.T) {
			model := llm.NewFake(answer(`{"questions": [
				{"topic": "actors", "text": "Who classifies an email?", "choices": ["An agent", "The system"]},
				{"topic": "outcomes", "text": "What does a classification record?", "choices": ["A category", "A category and a priority", "A category and a reason", "A category, a priority and a reason"]},
				{"topic": "boundaries", "text": "Who works a support case after it opens?", "choices": ["The support team", "This model"]},
				{"topic": "order", "text": "Does a person check a classification first?", "choices": ["Yes", "No"]},
				{"topic": "failures", "text": "What happens to an email that has no category?", "choices": []},
				{"topic": "external-systems", "text": "How does an email reach the system?", "choices": ["The mail provider sends it", "A person forwards it"]},
				{"topic": "consistency", "text": "Can an agent hold more than five open cases at one time?", "choices": ["No, at most five", "Yes, with no limit"]}
			]}`, 1500, 600))

			got, err := generate.Questions(context.Background(), model, description)
			require.NoError(t, err)

			require.Equal(t, generate.Questionnaire{
				Questions: []generate.Question{
					{Number: 1, Topic: "actors", Text: "Who classifies an email?", Choices: []generate.Choice{
						{Letter: "A", Text: "An agent"},
						{Letter: "B", Text: "The system"},
					}},
					{Number: 2, Topic: "outcomes", Text: "What does a classification record?", Choices: []generate.Choice{
						{Letter: "A", Text: "A category"},
						{Letter: "B", Text: "A category and a priority"},
						{Letter: "C", Text: "A category and a reason"},
						{Letter: "D", Text: "A category, a priority and a reason"},
					}},
					{Number: 3, Topic: "boundaries", Text: "Who works a support case after it opens?", Choices: []generate.Choice{
						{Letter: "A", Text: "The support team"},
						{Letter: "B", Text: "This model"},
					}},
					{Number: 4, Topic: "order", Text: "Does a person check a classification first?", Choices: []generate.Choice{
						{Letter: "A", Text: "Yes"},
						{Letter: "B", Text: "No"},
					}},
					{Number: 5, Topic: "failures", Text: "What happens to an email that has no category?", Choices: []generate.Choice{}},
					{Number: 6, Topic: "external-systems", Text: "How does an email reach the system?", Choices: []generate.Choice{
						{Letter: "A", Text: "The mail provider sends it"},
						{Letter: "B", Text: "A person forwards it"},
					}},
					{Number: 7, Topic: "consistency", Text: "Can an agent hold more than five open cases at one time?", Choices: []generate.Choice{
						{Letter: "A", Text: "No, at most five"},
						{Letter: "B", Text: "Yes, with no limit"},
					}},
				},
				Usage: llm.Usage{InputTokens: 1500, OutputTokens: 600},
			}, got)
		})

		t.Run("an answer of eight questions gives an error that names the eight questions and the limit of seven, the tokens of the call and no questions", func(t *testing.T) {
			model := llm.NewFake(answer(`{"questions": [
				{"topic": "actors", "text": "Question one?", "choices": []},
				{"topic": "actors", "text": "Question two?", "choices": []},
				{"topic": "actors", "text": "Question three?", "choices": []},
				{"topic": "actors", "text": "Question four?", "choices": []},
				{"topic": "actors", "text": "Question five?", "choices": []},
				{"topic": "actors", "text": "Question six?", "choices": []},
				{"topic": "actors", "text": "Question seven?", "choices": []},
				{"topic": "actors", "text": "Question eight?", "choices": []}
			]}`, 800, 90))

			got, err := generate.Questions(context.Background(), model, description)

			require.ErrorContains(t, err, "8 questions")
			require.Regexp(t, `\b7\b`, err.Error())
			require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 800, OutputTokens: 90}}, got)
		})

		t.Run("an answer with a question of five choices gives an error that names the question, the five choices and the limit of four, and no questions", func(t *testing.T) {
			model := llm.NewFake(answer(`{"questions": [
				{"topic": "actors", "text": "Who classifies an email?", "choices": ["An agent", "The system"]},
				{"topic": "outcomes", "text": "What does a classification record?", "choices": ["A category", "A priority", "A reason", "A tag", "A note"]}
			]}`, 800, 90))

			got, err := generate.Questions(context.Background(), model, description)

			require.ErrorContains(t, err, "question 2")
			require.ErrorContains(t, err, "5 choices")
			require.Regexp(t, `\b4\b`, err.Error())
			require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 800, OutputTokens: 90}}, got)
		})

		t.Run("an answer with a topic outside the list gives an error that names the topic and its question, and no questions", func(t *testing.T) {
			model := llm.NewFake(answer(`{"questions": [
				{"topic": "actors", "text": "Who classifies an email?", "choices": []},
				{"topic": "order", "text": "Does a person check a classification first?", "choices": []},
				{"topic": "pricing", "text": "Does a support case cost money?", "choices": []}
			]}`, 800, 90))

			got, err := generate.Questions(context.Background(), model, description)

			require.ErrorContains(t, err, `"pricing"`)
			require.ErrorContains(t, err, "question 3")
			require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 800, OutputTokens: 90}}, got)
		})

		t.Run("an answer with a blank text on a question gives an error that names the question, and no questions", func(t *testing.T) {
			model := llm.NewFake(answer(`{"questions": [
				{"topic": "actors", "text": "Who classifies an email?", "choices": []},
				{"topic": "order", "text": "  ", "choices": []}
			]}`, 800, 90))

			got, err := generate.Questions(context.Background(), model, description)

			require.ErrorContains(t, err, "question 2")
			require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 800, OutputTokens: 90}}, got)
		})

		t.Run("an answer with a blank text on a choice gives an error that names the question, and no questions", func(t *testing.T) {
			model := llm.NewFake(answer(`{"questions": [
				{"topic": "actors", "text": "Who classifies an email?", "choices": ["An agent", "The system"]},
				{"topic": "order", "text": "Does a person check a classification first?", "choices": ["Yes", "  "]}
			]}`, 800, 90))

			got, err := generate.Questions(context.Background(), model, description)

			require.ErrorContains(t, err, "question 2")
			require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 800, OutputTokens: 90}}, got)
		})

		t.Run("an answer with no list of questions gives an error that says so, and no questions", func(t *testing.T) {
			for _, text := range []string{`{}`, `{"questions": null}`} {
				model := llm.NewFake(answer(text, 800, 90))

				got, err := generate.Questions(context.Background(), model, description)

				require.ErrorContains(t, err, "no list of questions", text)
				require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 800, OutputTokens: 90}}, got, text)
			}
		})

		t.Run("an answer with a key that the form does not have gives an error that names the key, and no questions", func(t *testing.T) {
			for key, text := range map[string]string{
				"notes": `{"questions": [], "notes": "The description is clear."}`,
				"why":   `{"questions": [{"topic": "actors", "text": "Who classifies an email?", "choices": [], "why": "The description names no role."}]}`,
			} {
				model := llm.NewFake(answer(text, 800, 90))

				got, err := generate.Questions(context.Background(), model, description)

				require.ErrorContains(t, err, `"`+key+`"`)
				require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 800, OutputTokens: 90}}, got, key)
			}
		})

		t.Run("an answer with a question that has no list of choices gives an error that names the question, and no questions", func(t *testing.T) {
			model := llm.NewFake(answer(`{"questions": [
				{"topic": "actors", "text": "Who classifies an email?", "choices": []},
				{"topic": "order", "text": "Does a person check a classification first?"}
			]}`, 800, 90))

			got, err := generate.Questions(context.Background(), model, description)

			require.ErrorContains(t, err, "question 2")
			require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 800, OutputTokens: 90}}, got)
		})

		t.Run("an answer that is not JSON gives an error, the tokens of the call and no questions", func(t *testing.T) {
			model := llm.NewFake(answer("1. How does an email reach the system?", 700, 20))

			got, err := generate.Questions(context.Background(), model, description)

			require.Error(t, err)
			require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 700, OutputTokens: 20}}, got)
		})

		t.Run("an answer with text after its JSON gives an error, and no questions", func(t *testing.T) {
			model := llm.NewFake(answer(`{"questions": []} {"questions": []}`, 800, 90))

			got, err := generate.Questions(context.Background(), model, description)

			require.Error(t, err)
			require.Equal(t, generate.Questionnaire{Usage: llm.Usage{InputTokens: 800, OutputTokens: 90}}, got)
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
