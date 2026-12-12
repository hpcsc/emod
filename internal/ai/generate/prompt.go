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

const draftInstruction = `The user turn holds a description of a domain, written by a facilitator before an event modeling workshop. Draft an event model in emod from the description: the commands that people and systems send, the events that record what happens, the views that people read, the automations that react to events, the translations of messages from external systems, and the slices that hold each step.

Answer with the whole emod source of the model in one fenced code block.`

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
