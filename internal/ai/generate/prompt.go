package generate

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/hpcsc/emod/examples"
	"github.com/hpcsc/emod/internal/cue"
	"github.com/hpcsc/emod/internal/linter"
)

//go:embed prompt/dsl-summary.md
var dslSummary string

const draftExample = "all_patterns"

const draftInstruction = `The user turn holds a description of a domain, written by a facilitator before an event modeling workshop. Draft an event model in emod from the description: the commands that people and systems send, the events that record what happens, the views that people read, the automations that react to events, the translations that send information to external systems, and the slices that hold each step.`

const (
	commentMark      = "#"
	assumptionWord   = "Assumption"
	ruleWord         = "Rule"
	commentSeparator = ":"
)

const houseRules = `
The house rules of the draft. Follow each of them, also where the example above does otherwise:

- State each gap as an assumption: each question that the group left open, and each gap of the description that the draft fills. Write each assumption as one comment line directly above model, and number the assumptions from 1:

  %[1]s
  %[2]s

- Write each rule of the domain that an answer states as one comment line directly above the slice that the rule constrains:

  %[3]s

- Give each slice a description of one sentence that tells what the slice does. It is not the description of the domain in the user turn.
- Write the model in the aggregate style: put each slice in an aggregate of a context, and give no context a mode.
- Write no spec, no invariants block and no "command -> rejected:" line in a flow, also where the example holds them.
- When a person starts a step, declare the screen of the step at the top level, and give the slice a shows block. Its reads names the view that the person reads, and its command names the command that the person sends.
- Give each failure that the business records its own event, which the flow of its command produces.
- Give each external system that the model sends information to a translation. An event that an external system sends to the model has source = external("<the name of the system>"), and needs no translation.

Answer with the whole emod source of the model in one fenced code block. The assumptions and the rules are comments in that source.
`

func draftPrompt() string {
	var builder strings.Builder
	builder.WriteString(draftInstruction)

	builder.WriteString("\n\nThis CUE schema gives the structure of every emod model:\n\n")
	fmt.Fprintf(&builder, "```cue\n%s\n```\n", strings.TrimSuffix(cue.Schema, "\n"))

	fmt.Fprintf(&builder, "\n%s", dslSummary)

	builder.WriteString("\nThe check of emod reports a diagnostic when a model breaks one of these lint rules:\n\n")
	for _, rule := range linter.Rules() {
		fmt.Fprintf(&builder, "- %s: %s\n", rule.Name, rule.Description)
	}

	for _, example := range examples.All() {
		if example.Name == draftExample {
			fmt.Fprintf(&builder, "\nThis example model passes the check. %s\n\n", example.Description)
			fmt.Fprintf(&builder, "```emod\n%s\n```\n", strings.TrimSuffix(example.Source, "\n"))
		}
	}

	fmt.Fprintf(&builder, houseRules,
		assumptionComment(1, "<the first assumption, in one sentence>"),
		assumptionComment(2, "<the next assumption>"),
		ruleComment("<the rule, in one sentence>"))
	return builder.String()
}

func draftTurn(request DraftRequest) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "The description of the domain:\n\n%s\n", request.Description)
	if len(request.Questions) == 0 {
		builder.WriteString("\nNobody asked a question about the description. Each gap of the description is an assumption of the draft: state each one.\n")
		return builder.String()
	}

	var answers, gaps strings.Builder
	for _, question := range request.Questions {
		if answer, found := request.answerTo(question); found {
			fmt.Fprintf(&answers, "\nQuestion %d: %s\nAnswer: %s\n", question.Number, question.Text, answer.text(question))
			continue
		}
		fmt.Fprintf(&gaps, "\nQuestion %d: %s\n", question.Number, question.Text)
		for _, choice := range question.Choices {
			fmt.Fprintf(&gaps, "- %s. %s\n", choice.Letter, choice.Text)
		}
	}

	if answers.Len() > 0 {
		builder.WriteString("\nThe group answered these questions. Draft the model that the answers give.\n")
		builder.WriteString(answers.String())
	}
	if gaps.Len() > 0 {
		builder.WriteString("\nThe group left these questions open. Each is a gap of the description: pick the answer that fits the description best, and state it as an assumption of the draft.\n")
		builder.WriteString(gaps.String())
	}
	return builder.String()
}

func assumptionComment(number int, text string) string {
	return fmt.Sprintf("%s %s %d%s %s", commentMark, assumptionWord, number, commentSeparator, text)
}

func ruleComment(text string) string {
	return fmt.Sprintf("%s %s%s %s", commentMark, ruleWord, commentSeparator, text)
}
