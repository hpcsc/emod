package specs

import (
	"slices"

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
	NoRejectionPath         Kind = "no-rejection-path"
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

	refs, gapsOfSlices := entryAndInvariantGaps(model)
	commandFindings := make(map[*ast.Command]*diagnostic.Entry)
	for i, ref := range refs {
		for _, command := range ref.Slice.Commands {
			finding := linter.NoRejectionPath(model, command)
			if finding == nil {
				continue
			}
			commandFindings[command] = finding
			invariants := scopeInvariants(ref)
			if hasGapOfCommand(gapsOfSlices[i], command.Name) || len(invariants) == 0 {
				continue
			}
			gapsOfSlices[i] = append(gapsOfSlices[i], Gap{
				Kind:       NoRejectionPath,
				SliceRef:   ref,
				Command:    command,
				Invariants: slices.Clone(invariants),
				Findings:   []*diagnostic.Entry{finding},
			})
		}
	}
	for _, ref := range refs {
		for _, command := range ref.Slice.Commands {
			if finding, found := commandFindings[command]; found {
				addToGapsOfCommand(gapsOfSlices, command.Name, finding)
			}
		}
	}

	return slices.Concat(gapsOfSlices...)
}

func entryAndInvariantGaps(model *ast.Model) ([]ast.SliceRef, [][]Gap) {
	var refs []ast.SliceRef
	var gapsOfSlices [][]Gap
	for _, context := range model.Contexts {
		invariantGapsPlaced := make(map[*ast.Aggregate]bool)
		for _, ref := range context.SliceRefs() {
			gaps := rejectionEntryGaps(ref)
			command := firstCommand(ref.Slice)
			if command != nil && !invariantGapsPlaced[ref.Aggregate] {
				invariantGapsPlaced[ref.Aggregate] = true
				gaps = append(gaps, invariantGaps(ref, command)...)
			}
			refs = append(refs, ref)
			gapsOfSlices = append(gapsOfSlices, gaps)
		}
	}

	return refs, gapsOfSlices
}

func hasGapOfCommand(gaps []Gap, commandName string) bool {
	return slices.ContainsFunc(gaps, func(gap Gap) bool { return gap.Command.Name == commandName })
}

func addToGapsOfCommand(gapsOfSlices [][]Gap, commandName string, finding *diagnostic.Entry) {
	for _, gaps := range gapsOfSlices {
		for i := range gaps {
			if gaps[i].Command.Name == commandName && gaps[i].Findings[0] != finding {
				gaps[i].Findings = append(gaps[i].Findings, finding)
			}
		}
	}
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
