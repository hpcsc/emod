package suggest

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/linter"
	"github.com/hpcsc/emod/internal/specs"
)

const specsPrompt = `You write the specs that a slice of an emod model lacks. The user gives you the slice as the file writes it, the invariants of its scope, its gaps, and the declarations that the gaps name. A gap is a spec that the slice lacks, and the kind of the gap says what the spec states.

Write one spec for each gap:

- payload: values that agree across given, when and then, such as the same identifier in the history, in the when and in the then. In a DCB context, give each tagged field of a given event the value that the decides_on of the command reads from the when payload. Give a field null when the spec does not need it. Write a date as YYYY-MM-DD, a timestamp in RFC 3339, and a uuid in the 8-4-4-4-12 form.
- name: a short sentence about the behaviour, in the words of the domain, in the style of the specs that the slice already has.

Answer in the JSON form of the request.
`

const rejectionText = `
A gap of the kind rejection-without-spec, invariant-never-exercised or no-rejection-path asks for a spec in which an invariant of the gap rejects the command:

- when: the command of the gap.
- given: a history of events that breaks the invariant, so that the command is rejected. Name only events of the boundary of the gap.
- then: rejected(...) by an invariant of the gap.
`

const outcomeText = `
A gap of the kind outcome-without-spec asks for a spec in which the command produces the event of the gap:

- when: the command of the gap.
- given: a history of events that leads the command to this outcome. Name only events of the boundary of the gap.
- then: a list of events that holds the event of the gap, alone or beside other outcome events of the gap. Name only outcome events of the gap.
`

const viewText = `
A gap of the kind view-without-spec asks for a spec in which the view of the gap shows a history of events. No lint rule reports this gap, so the answer must give it a spec:

- when: none. A view has no command to exercise, so the spec has no when.
- given: a history of events that the view subscribes to. Name only events of the boundary of the gap.
- then: view(...) with the view of the gap.
`

const automationText = `
A gap of the kind automation-without-spec asks for a spec in which the automation of the gap issues its command. No lint rule reports this gap, so the answer must give it a spec:

- when: the on event of the gap. An automation on an every schedule has no on event, so its spec has no when.
- given: a history of events that gives the automation its work, from the events that the view it reads subscribes to. Name only events of the boundary of the gap.
- then: command(...) with the command that the automation issues.
`

const checkText = `
The check of emod reads the file with your specs added. It reports a diagnostic for each of these rules that the file breaks:
`

func systemPrompt(gaps sliceGaps) string {
	ruleNames := map[string]bool{"spec/given-outside-boundary": true}
	for _, finding := range gaps.findings() {
		ruleNames[finding.RuleName] = true
	}

	var builder strings.Builder
	builder.WriteString(specsPrompt)
	if gaps.asksFor(specs.RejectedForm) {
		builder.WriteString(rejectionText)
	}
	if gaps.asksFor(specs.EventsForm) {
		builder.WriteString(outcomeText)
	}
	if gaps.asksFor(specs.ViewForm) {
		builder.WriteString(viewText)
	}
	if gaps.asksFor(specs.CommandForm) {
		builder.WriteString(automationText)
	}
	builder.WriteString(checkText)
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
	fmt.Fprintf(builder, "\nGap %d (%s): %s, then %s\n", gap.Number, gap.Kind, whenOf(gap), thenOf(gap))
	fmt.Fprintf(builder, "  boundary: %s\n", strings.Join(namesOf(gap.Boundary), ", "))
	if len(gap.Findings) == 0 {
		builder.WriteString("  no lint rule reports this gap, so the answer must give it a spec\n")
		return
	}
	if !gap.ShownOpenByItsFindings() {
		builder.WriteString("  a spec of another gap of its command also closes its findings, so the answer must give this gap a spec\n")
	}
	builder.WriteString("  findings that the spec closes:\n")
	for _, finding := range gap.Findings {
		fmt.Fprintf(builder, "    %s\n", finding.String())
	}
}

func whenOf(gap numberedGap) string {
	name, _ := gap.When()
	if name == "" {
		return "no when"
	}

	return "when " + name
}

func thenOf(gap numberedGap) string {
	switch gap.Kind.ThenForm() {
	case specs.RejectedForm:
		var invariants []string
		for _, invariant := range gap.Invariants {
			invariants = append(invariants, invariant.Name)
		}
		return "rejected by one of " + strings.Join(invariants, ", ")
	case specs.EventsForm:
		return fmt.Sprintf("a list of events that holds %s, from the outcome events %s", gap.Event.Name, strings.Join(namesOf(gap.OutcomeEvents), ", "))
	case specs.ViewForm:
		return "the view " + gap.View.Name
	case specs.CommandForm:
		if gap.OnEvent == nil {
			return fmt.Sprintf("the command %s, which the automation %s issues every %q", gap.Automation.Command, gap.Automation.Name, gap.Automation.Schedule)
		}
		return fmt.Sprintf("the command %s, which the automation %s issues on %s", gap.Automation.Command, gap.Automation.Name, gap.OnEvent.Name)
	}

	return "of no form that emod can write"
}

func namesOf(events []*ast.Event) []string {
	var names []string
	for _, event := range events {
		names = append(names, event.Name)
	}

	return names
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
	for _, command := range gaps.whenCommands() {
		if !inside(command.NamePos) {
			declarations = append(declarations, linesBetween(lines, command.NamePos, command.ClosePos))
		}
	}
	events := uniqueByName(slices.Concat(gaps.boundary(), gaps.outcomeEvents(), gaps.onEvents()), func(event *ast.Event) string { return event.Name })
	for _, event := range events {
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
