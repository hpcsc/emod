package generate

import (
	"fmt"
	"strings"
)

const draftInstruction = `The user turn holds a description of a domain, written by a facilitator before an event modeling workshop. Draft an event model in emod from the description: the commands that people and systems send, the events that record what happens, the views that people read, the automations that react to events, the translations of messages from external systems, and the slices that hold each step.

Answer with the whole emod source of the model in one fenced code block.`

func draftPrompt() string {
	return draftInstruction
}

func draftTurn(request DraftRequest) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "The description of the domain:\n\n%s\n", request.Description)
	return builder.String()
}
