package review

import (
	"slices"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/linter"
)

var relatedLintRules = map[string][]string{
	"ai/weak-naming":        {"state-obsession", "property-sourcing", "command-in-disguise", "command-past-tense", "view-naming"},
	"ai/hollow-event":       {"state-obsession", "property-sourcing", "command-in-disguise", "command-past-tense", "view-naming"},
	"ai/command-overloaded": {"left-chair"},
}

func withoutLintRepeats(findings []Finding, model *ast.Model) []Finding {
	lintFindings := linter.Lint(model)
	return slices.DeleteFunc(findings, func(finding Finding) bool {
		return slices.ContainsFunc(lintFindings, func(lintFinding *diagnostic.Entry) bool {
			return lintFinding.Line == finding.Line && lintFinding.Column == finding.Column &&
				slices.Contains(relatedLintRules[finding.RuleName], lintFinding.RuleName)
		})
	})
}
