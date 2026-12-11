package specs

import (
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/linter"
)

// Kind names what a gap lacks, after the rule whose finding the gap carries
// first.
type Kind string

const (
	RejectionWithoutSpec    Kind = "rejection-without-spec"
	InvariantNeverExercised Kind = "invariant-never-exercised"
)

// Gap is a spec that a model does not have, with the shape of the spec that
// closes it: its when names Command, its then can name each of Invariants, and
// Findings are the lint findings that it closes, its own first.
type Gap struct {
	ast.SliceRef
	Kind       Kind
	Command    *ast.Command
	Invariants []*ast.Invariant
	Findings   []*diagnostic.Entry
}

// Gaps answers the rejection gaps of model, slice by slice in source order.
func Gaps(model *ast.Model) []Gap {
	if model == nil {
		return nil
	}

	var gaps []Gap
	for _, context := range model.Contexts {
		invariantGapsPlaced := make(map[*ast.Aggregate]bool)
		for _, ref := range context.SliceRefs() {
			gaps = append(gaps, rejectionEntryGaps(ref)...)
			command := firstCommand(ref.Slice)
			if command != nil && !invariantGapsPlaced[ref.Aggregate] {
				invariantGapsPlaced[ref.Aggregate] = true
				gaps = append(gaps, invariantGaps(ref, command)...)
			}
		}
	}

	return gaps
}

func rejectionEntryGaps(ref ast.SliceRef) []Gap {
	var gaps []Gap
	for _, rejection := range ref.Slice.Rejections {
		finding := linter.RejectionWithoutSpec(ref.Slice, rejection)
		if finding == nil {
			continue
		}
		command := declaredCommand(ref.Context, rejection.CommandName)
		invariant := scopeInvariant(ref, rejection.InvariantName)
		if command == nil || invariant == nil {
			continue
		}
		gaps = append(gaps, Gap{
			Kind:       RejectionWithoutSpec,
			SliceRef:   ref,
			Command:    command,
			Invariants: []*ast.Invariant{invariant},
			Findings:   []*diagnostic.Entry{finding},
		})
	}

	return gaps
}

func invariantGaps(ref ast.SliceRef, command *ast.Command) []Gap {
	var gaps []Gap
	for _, invariant := range scopeInvariants(ref) {
		finding := linter.InvariantNeverExercised(ref.Context, ref.Aggregate, invariant)
		if finding == nil {
			continue
		}
		gaps = append(gaps, Gap{
			Kind:       InvariantNeverExercised,
			SliceRef:   ref,
			Command:    command,
			Invariants: []*ast.Invariant{invariant},
			Findings:   []*diagnostic.Entry{finding},
		})
	}

	return gaps
}

func firstCommand(slice *ast.Slice) *ast.Command {
	for _, command := range slice.Commands {
		if command.Name != "" {
			return command
		}
	}

	return nil
}

func declaredCommand(context *ast.Context, name string) *ast.Command {
	if name == "" {
		return nil
	}
	for _, slice := range context.AllSlices() {
		for _, command := range slice.Commands {
			if command.Name == name {
				return command
			}
		}
	}

	return nil
}

func scopeInvariant(ref ast.SliceRef, name string) *ast.Invariant {
	if name == "" {
		return nil
	}
	for _, invariant := range scopeInvariants(ref) {
		if invariant.Name == name {
			return invariant
		}
	}

	return nil
}

func scopeInvariants(ref ast.SliceRef) []*ast.Invariant {
	if ref.Aggregate != nil {
		return ref.Aggregate.Invariants
	}

	return ref.Context.Invariants
}
