package generate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hpcsc/emod/internal/llm"
)

const (
	maxQuestions = 7
	maxChoices   = 4
)

var topics = []struct {
	name  string
	gives string
}{
	{name: "actors", gives: "who starts each step: a person in a role, or the system itself"},
	{name: "outcomes", gives: "what each step records when it succeeds"},
	{name: "boundaries", gives: "which steps belong in this model, and which belong to another system or team"},
	{name: "order", gives: "which step happens before another, and whether a person checks a result before the next step"},
	{name: "failures", gives: "what can go wrong in a step, and what the business records when it does"},
	{name: "external-systems", gives: "which systems outside the model send or get information, and how it arrives"},
	{name: "consistency", gives: "a rule that spans two or more entities"},
}

const questionsPrompt = `The user turn holds a description of a domain, written by a facilitator before an event modeling workshop. A later step drafts an event model from the description: the commands that people and systems send, the events that record what happens, the views that people read, the automations that react to events, the translations of messages from external systems, and the slices that hold each step.

Before the draft, ask the group the questions that the description leaves open. Ask only about a gap whose answer changes the structure of the model: for example, whether a fact arrives as an external event in place of a command that a person sends, or whether a step needs a slice that the draft otherwise leaves out. Do not ask what the description already answers. Do not ask about names, wording, fields or screens: the draft states those as assumptions. When the description has no gap that changes the structure of the model, ask no question and give an empty list of questions.`

type Questionnaire struct {
	Questions []Question
	Usage     llm.Usage
}

type Question struct {
	Number  int
	Topic   string
	Text    string
	Choices []Choice
}

type Choice struct {
	Letter string
	Text   string
}

type questionsOutput struct {
	Questions *[]struct {
		Topic   string    `json:"topic"`
		Text    string    `json:"text"`
		Choices *[]string `json:"choices"`
	} `json:"questions"`
}

func questionsOutputIn(text string) (questionsOutput, error) {
	if !json.Valid([]byte(text)) {
		return questionsOutput{}, errors.New("the answer is not one JSON value")
	}
	var output questionsOutput
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&output); err != nil {
		return questionsOutput{}, err
	}
	if err := output.check(); err != nil {
		return questionsOutput{}, err
	}
	return output, nil
}

func (o questionsOutput) check() error {
	if o.Questions == nil {
		return errors.New("the answer has no list of questions")
	}
	if len(*o.Questions) > maxQuestions {
		return fmt.Errorf("the model asked %d questions, and the limit is %d", len(*o.Questions), maxQuestions)
	}
	for i, asked := range *o.Questions {
		number := i + 1
		if !slices.Contains(topicNames(), asked.Topic) {
			return fmt.Errorf("question %d has the topic %q, which is not one of %s", number, asked.Topic, strings.Join(topicNames(), ", "))
		}
		if strings.TrimSpace(asked.Text) == "" {
			return fmt.Errorf("question %d has no text", number)
		}
		if asked.Choices == nil {
			return fmt.Errorf("question %d has no list of choices", number)
		}
		if len(*asked.Choices) > maxChoices {
			return fmt.Errorf("question %d has %d choices, and the limit is %d", number, len(*asked.Choices), maxChoices)
		}
		for place, text := range *asked.Choices {
			if strings.TrimSpace(text) == "" {
				return fmt.Errorf("choice %s of question %d has no text", o.letter(place), number)
			}
		}
	}
	return nil
}

func (o questionsOutput) questions() []Question {
	questions := make([]Question, len(*o.Questions))
	for i, asked := range *o.Questions {
		choices := make([]Choice, len(*asked.Choices))
		for place, text := range *asked.Choices {
			choices[place] = Choice{Letter: o.letter(place), Text: text}
		}
		questions[i] = Question{Number: i + 1, Topic: asked.Topic, Text: asked.Text, Choices: choices}
	}
	return questions
}

func (o questionsOutput) letter(place int) string {
	return string(rune('A' + place))
}

func Questions(ctx context.Context, model llm.Model, description string) (Questionnaire, error) {
	response, err := model.Generate(ctx, llm.GenerateRequest{
		System:   systemPrompt(),
		Messages: []llm.Message{{Role: "user", Content: description}},
		Schema:   questionsSchema(),
		Effort:   llm.EffortMedium,
	})
	if err != nil {
		return Questionnaire{Usage: response.Usage}, err
	}
	output, err := questionsOutputIn(response.Text)
	if err != nil {
		return Questionnaire{Usage: response.Usage}, fmt.Errorf("the answer of the model does not fit the form of the questions: %w", err)
	}
	return Questionnaire{Questions: output.questions(), Usage: response.Usage}, nil
}

func systemPrompt() string {
	var topicList strings.Builder
	for _, topic := range topics {
		fmt.Fprintf(&topicList, "- %s: %s\n", topic.name, topic.gives)
	}
	return questionsPrompt + fmt.Sprintf(`

Ask at most %d questions, the most important first. Give each question up to %d options that the group can pick from. Write each option in choices as a short answer with no letter: emod gives each option its letter from its place in the list. Give a question no option when only a free answer fits it.

Give each question one topic from this list:

%s
Ask a consistency question only when the description names a rule that spans two or more entities, for example "a member holds at most five copies at one time". A rule inside one entity is not a consistency question.`, maxQuestions, maxChoices, topicList.String())
}

func questionsSchema() json.RawMessage {
	question := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"topic":   map[string]any{"type": "string", "enum": topicNames()},
			"text":    map[string]any{"type": "string"},
			"choices": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
		"required":             []string{"topic", "text", "choices"},
		"additionalProperties": false,
	}
	document, _ := json.Marshal(map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"questions": map[string]any{"type": "array", "items": question}},
		"required":             []string{"questions"},
		"additionalProperties": false,
	})
	return document
}

func topicNames() []string {
	names := make([]string, len(topics))
	for i, topic := range topics {
		names[i] = topic.name
	}
	return names
}
