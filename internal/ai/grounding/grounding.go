package grounding

import (
	"fmt"
	"strings"

	"github.com/hpcsc/emod/examples"
	"github.com/hpcsc/emod/internal/cue"
	"github.com/hpcsc/emod/internal/linter"
)

func Text() string {
	var builder strings.Builder
	builder.WriteString("emod is a language for event models. This CUE schema gives the structure of every emod model:\n\n")
	writeFenced(&builder, "cue", cue.Schema)

	builder.WriteString("\nThe check of emod reports a diagnostic when a model breaks one of these lint rules:\n\n")
	for _, rule := range linter.Rules() {
		fmt.Fprintf(&builder, "- %s: %s\n", rule.Name, rule.Description)
	}

	builder.WriteString("\nThese example models pass the check.\n")
	for _, example := range examples.All() {
		fmt.Fprintf(&builder, "\n%s: %s\n\n", example.Name, example.Description)
		writeFenced(&builder, "hcl", example.Source)
	}
	return builder.String()
}

func writeFenced(builder *strings.Builder, language, text string) {
	fmt.Fprintf(builder, "```%s\n%s\n```\n", language, strings.TrimSuffix(text, "\n"))
}
