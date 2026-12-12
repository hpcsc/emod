package suggest

import (
	"slices"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/linter"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/specs"
)

type numberedGap struct {
	specs.Gap
	Number int
}

type sliceGaps struct {
	ast.SliceRef
	numbered []numberedGap
}

func groupBySlice(gaps []specs.Gap) []sliceGaps {
	var grouped []sliceGaps
	positions := make(map[*ast.Slice]int)
	for _, gap := range gaps {
		position, found := positions[gap.Slice]
		if !found {
			position = len(grouped)
			positions[gap.Slice] = position
			grouped = append(grouped, sliceGaps{SliceRef: gap.SliceRef})
		}
		numbered := numberedGap{Gap: gap, Number: len(grouped[position].numbered) + 1}
		grouped[position].numbered = append(grouped[position].numbered, numbered)
	}

	return grouped
}

func (s sliceGaps) asksFor(form specs.ThenForm) bool {
	return slices.ContainsFunc(s.numbered, func(gap numberedGap) bool { return gap.Kind.ThenForm() == form })
}

func (s sliceGaps) gap(number int) (numberedGap, bool) {
	index := slices.IndexFunc(s.numbered, func(gap numberedGap) bool { return gap.Number == number })
	if index < 0 {
		return numberedGap{}, false
	}

	return s.numbered[index], true
}

func (s sliceGaps) plain() []specs.Gap {
	plain := make([]specs.Gap, 0, len(s.numbered))
	for _, gap := range s.numbered {
		plain = append(plain, gap.Gap)
	}

	return plain
}

func (s sliceGaps) whenCommands() []*ast.Command {
	var commands []*ast.Command
	for _, gap := range s.numbered {
		if gap.Command != nil {
			commands = append(commands, gap.Command)
		}
	}

	return uniqueByName(commands, func(command *ast.Command) string { return command.Name })
}

func (s sliceGaps) views() []*ast.View {
	var views []*ast.View
	for _, gap := range s.numbered {
		if gap.View != nil {
			views = append(views, gap.View)
		}
	}

	return uniqueByName(views, func(view *ast.View) string { return view.Name })
}

func (s sliceGaps) onEvents() []*ast.Event {
	var events []*ast.Event
	for _, gap := range s.numbered {
		if gap.OnEvent != nil {
			events = append(events, gap.OnEvent)
		}
	}

	return uniqueByName(events, func(event *ast.Event) string { return event.Name })
}

func (s sliceGaps) issuedCommands() []string {
	names := make([]string, 0, len(s.numbered))
	for _, gap := range s.numbered {
		if gap.Automation != nil && !slices.Contains(names, gap.Automation.Command) {
			names = append(names, gap.Automation.Command)
		}
	}

	return names
}

func (s sliceGaps) boundary() []*ast.Event {
	var events []*ast.Event
	for _, gap := range s.numbered {
		events = append(events, gap.Boundary...)
	}

	return uniqueByName(events, func(event *ast.Event) string { return event.Name })
}

func (s sliceGaps) outcomeEvents() []*ast.Event {
	var events []*ast.Event
	for _, gap := range s.numbered {
		events = append(events, gap.OutcomeEvents...)
	}

	return uniqueByName(events, func(event *ast.Event) string { return event.Name })
}

func (s sliceGaps) invariants() []*ast.Invariant {
	var invariants []*ast.Invariant
	for _, gap := range s.numbered {
		invariants = append(invariants, gap.Invariants...)
	}

	return uniqueByName(invariants, func(invariant *ast.Invariant) string { return invariant.Name })
}

func (s sliceGaps) findings() []*diagnostic.Entry {
	var findings []*diagnostic.Entry
	for _, gap := range s.numbered {
		findings = append(findings, gap.Findings...)
	}

	return findings
}

func (s sliceGaps) baselineFor(before []*diagnostic.Entry, filename string) func(source string) []*diagnostic.Entry {
	return func(source string) []*diagnostic.Entry {
		answered, _ := oracle.Parse(source, filename)
		return append(slices.Clip(before), s.findingsOfFirstSpecs(answered)...)
	}
}

func (s sliceGaps) findingsOfFirstSpecs(answered *ast.Model) []*diagnostic.Entry {
	gapCommands := s.whenCommands()
	isGapCommand := func(name string) bool {
		return slices.ContainsFunc(gapCommands, func(command *ast.Command) bool { return command.Name == name })
	}

	var findings, noRejectionPaths []*diagnostic.Entry
	for _, slice := range answered.AllSlices() {
		for _, command := range slice.Commands {
			if !isGapCommand(command.Name) {
				if finding := linter.CommandWithoutSpec(answered, command); finding != nil {
					findings = append(findings, finding)
				}
				continue
			}
			if finding := linter.NoRejectionPath(answered, command); finding != nil {
				noRejectionPaths = append(noRejectionPaths, finding)
			}
		}
		for _, flow := range slice.Flows {
			if s.hasOutcomeGap(flow.CommandName, flow.EventName) {
				continue
			}
			if finding := linter.OutcomeWithoutSpec(slice, flow); finding != nil {
				findings = append(findings, finding)
			}
		}
	}

	return append(findings, diagnostic.Removed(noRejectionPaths, s.findings())...)
}

func (s sliceGaps) hasOutcomeGap(commandName, eventName string) bool {
	return slices.ContainsFunc(s.numbered, func(gap numberedGap) bool {
		return gap.Event != nil && gap.Event.Name == eventName && gap.Command.Name == commandName
	})
}

func (s sliceGaps) closed(failing []*diagnostic.Entry) int {
	var closed int
	for _, gap := range s.numbered {
		if len(diagnostic.Removed(gap.Findings, failing)) == len(gap.Findings) {
			closed++
		}
	}

	return closed
}

func uniqueByName[T any](items []T, name func(T) string) []T {
	seen := make(map[string]bool, len(items))
	var unique []T
	for _, item := range items {
		if !seen[name(item)] {
			seen[name(item)] = true
			unique = append(unique, item)
		}
	}

	return unique
}
