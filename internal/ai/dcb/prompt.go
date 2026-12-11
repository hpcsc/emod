package dcb

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/linter"
)

//go:embed brief.md
var brief string

func SystemPrompt(model *ast.Model, contextName string) string {
	contexts := contextsToPrint(model, contextName)
	if contextName == "" && len(contexts) == 0 {
		return ""
	}

	var builder strings.Builder
	builder.WriteString(brief)

	builder.WriteString("\nThe check of emod judges each DCB boundary with these rules:\n\n")
	for _, rule := range linter.Rules() {
		if isRuleOfDCBCheck(rule.Name) {
			fmt.Fprintf(&builder, "- %s: %s\n", rule.Name, rule.Description)
		}
	}

	if len(contexts) == 0 {
		return builder.String()
	}
	builder.WriteString("\nThe brief applies to the contexts in this emod source:\n\n")
	fmt.Fprintf(&builder, "```hcl\n%s```\n", formatter.Format(&ast.Model{Name: model.Name, Contexts: contexts}))
	return builder.String()
}

func contextsToPrint(model *ast.Model, contextName string) []*ast.Context {
	var contexts []*ast.Context
	for _, context := range model.Contexts {
		if contextName == "" {
			if context.Mode == "dcb" || context.Mode == "mixed" {
				contexts = append(contexts, context)
			}
		} else if context.Name == contextName {
			contexts = append(contexts, context)
		}
	}
	return contexts
}

func isRuleOfDCBCheck(name string) bool {
	switch name {
	case "dcb-in-aggregate-mode", "aggregate-in-dcb-mode", "spec/given-outside-boundary":
		return true
	}
	return strings.HasPrefix(name, "dcb/")
}
