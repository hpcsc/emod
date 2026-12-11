package specs

import (
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/specs"
)

type numberedGap struct {
	specs.Gap
	Number int
}

type sliceGaps struct {
	ast.SliceRef
	gaps []numberedGap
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
		numbered := numberedGap{Gap: gap, Number: len(grouped[position].gaps) + 1}
		grouped[position].gaps = append(grouped[position].gaps, numbered)
	}

	return grouped
}

func (s sliceGaps) gap(number int) numberedGap {
	return s.gaps[number-1]
}

func (s sliceGaps) specGaps() []specs.Gap {
	plain := make([]specs.Gap, 0, len(s.gaps))
	for _, gap := range s.gaps {
		plain = append(plain, gap.Gap)
	}

	return plain
}

func (s sliceGaps) commands() []*ast.Command {
	var commands []*ast.Command
	for _, gap := range s.gaps {
		commands = append(commands, gap.Command)
	}

	return uniqueByName(commands, func(command *ast.Command) string { return command.Name })
}

func (s sliceGaps) events() []*ast.Event {
	var events []*ast.Event
	for _, gap := range s.gaps {
		events = append(events, gap.Boundary...)
	}

	return uniqueByName(events, func(event *ast.Event) string { return event.Name })
}

func (s sliceGaps) invariants() []*ast.Invariant {
	var invariants []*ast.Invariant
	for _, gap := range s.gaps {
		invariants = append(invariants, gap.Invariants...)
	}

	return uniqueByName(invariants, func(invariant *ast.Invariant) string { return invariant.Name })
}

func (s sliceGaps) findings() []*diagnostic.Entry {
	var findings []*diagnostic.Entry
	for _, gap := range s.gaps {
		findings = append(findings, gap.Findings...)
	}

	return findings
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
