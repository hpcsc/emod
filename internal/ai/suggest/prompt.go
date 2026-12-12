package suggest

import (
	"fmt"
	"strings"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/linter"
)

const specsPrompt = `You write the rejection specs that a slice of an emod model lacks. The user gives you the slice as the file writes it, the invariants of its scope, its gaps, and the declarations that the gaps name. A gap is a spec that the slice lacks: its when names the command of the gap, and its then states that an invariant of the gap rejects the command.

Write one spec for each gap:

- given: a history of events that breaks the invariant, so that the command is rejected. Name only events of the boundary of the gap.
- when: the command of the gap.
- then: rejected by an invariant of the gap.
- payload: values that agree across given, when and then, such as the same identifier in the history and in the command. In a DCB context, give each tagged field of a given event the value that the decides_on of the command reads from the when payload. Give a field null when the spec does not need it. Write a date as YYYY-MM-DD, a timestamp in RFC 3339, and a uuid in the 8-4-4-4-12 form.
- name: a short sentence about the behaviour, in the words of the domain, in the style of the specs that the slice already has.

Answer in the JSON form of the request.

The check of emod reads the file with your specs added. It reports a diagnostic for each of these rules that the file breaks:
`

func systemPrompt(gaps sliceGaps) string {
	ruleNames := map[string]bool{"spec/given-outside-boundary": true}
	for _, finding := range gaps.findings() {
		ruleNames[finding.RuleName] = true
	}

	var builder strings.Builder
	builder.WriteString(specsPrompt)
	for _, rule := range linter.Rules() {
		if ruleNames[rule.Name] {
			fmt.Fprintf(&builder, "\n- %s: %s", rule.Name, rule.Description)
		}
	}

	return builder.String() + "\n"
}

func userTurn(source string, gaps sliceGaps) string {
	lines := strings.Split(source, "\n")
	scope := scopeOf(gaps.SliceRef)

	var builder strings.Builder
	fmt.Fprintf(&builder, "The slice %q of %s, as the file writes it:\n\n", gaps.Slice.Name, scope)
	writeFenced(&builder, linesBetween(lines, gaps.Slice.NamePos, gaps.Slice.ClosePos))

	fmt.Fprintf(&builder, "\nThe invariants of %s:\n\n", scope)
	for _, invariant := range gaps.ScopeInvariants() {
		fmt.Fprintf(&builder, "- %s: %s\n", invariant.Name, invariant.Statement)
	}

	builder.WriteString("\nThe gaps of the slice:\n")
	for _, gap := range gaps.numbered {
		writeGap(&builder, gap)
	}

	if declarations := declarationsOutside(lines, gaps); len(declarations) > 0 {
		builder.WriteString("\nThe declarations that the gaps name from other slices, as the file writes them:\n\n")
		writeFenced(&builder, strings.Join(declarations, "\n\n"))
	}

	return builder.String()
}

func writeGap(builder *strings.Builder, gap numberedGap) {
	var names, boundary []string
	for _, invariant := range gap.Invariants {
		names = append(names, invariant.Name)
	}
	for _, event := range gap.Boundary {
		boundary = append(boundary, event.Name)
	}

	fmt.Fprintf(builder, "\nGap %d (%s): when %s, then rejected by one of %s\n", gap.Number, gap.Kind, gap.Command.Name, strings.Join(names, ", "))
	fmt.Fprintf(builder, "  boundary: %s\n", strings.Join(boundary, ", "))
	builder.WriteString("  findings that the spec closes:\n")
	for _, finding := range gap.Findings {
		fmt.Fprintf(builder, "    %s\n", finding.String())
	}
}

func scopeOf(ref ast.SliceRef) string {
	if ref.Aggregate != nil {
		return fmt.Sprintf("aggregate %q in context %q", ref.Aggregate.Name, ref.Context.Name)
	}

	return fmt.Sprintf("context %q", ref.Context.Name)
}

func declarationsOutside(lines []string, gaps sliceGaps) []string {
	inside := func(position ast.Position) bool {
		return position.Line >= gaps.Slice.NamePos.Line && position.Line <= gaps.Slice.ClosePos.Line
	}

	var declarations []string
	for _, command := range gaps.commands() {
		if !inside(command.NamePos) {
			declarations = append(declarations, linesBetween(lines, command.NamePos, command.ClosePos))
		}
	}
	for _, event := range gaps.boundary() {
		if !inside(event.NamePos) {
			declarations = append(declarations, linesBetween(lines, event.NamePos, event.ClosePos))
		}
	}

	return declarations
}

func linesBetween(lines []string, first, last ast.Position) string {
	return strings.Join(lines[first.Line-1:last.Line], "\n")
}

func writeFenced(builder *strings.Builder, text string) {
	fmt.Fprintf(builder, "```hcl\n%s\n```\n", text)
}
