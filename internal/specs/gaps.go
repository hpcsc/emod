package specs

import (
	"slices"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/linter"
)

type ThenForm string

const (
	RejectedForm ThenForm = "rejected"
	EventsForm   ThenForm = "events"
	ViewForm     ThenForm = "view"
	CommandForm  ThenForm = "command"
)

// Kind names what a gap lacks, after the lint rule that reports the gap once
// its command has a spec, or after the element whose spec the slice lacks when
// no rule reports the gap.
type Kind string

const (
	RejectionWithoutSpec    Kind = "rejection-without-spec"
	InvariantNeverExercised Kind = "invariant-never-exercised"
	NoRejectionPath         Kind = "no-rejection-path"
	OutcomeWithoutSpec      Kind = "outcome-without-spec"
	ViewWithoutSpec         Kind = "view-without-spec"
	AutomationWithoutSpec   Kind = "automation-without-spec"
)

func (k Kind) ThenForm() ThenForm {
	switch k {
	case RejectionWithoutSpec, InvariantNeverExercised, NoRejectionPath:
		return RejectedForm
	case OutcomeWithoutSpec:
		return EventsForm
	case ViewWithoutSpec:
		return ViewForm
	case AutomationWithoutSpec:
		return CommandForm
	}

	return ""
}

// Gap is a spec that a model does not have, with the shape of the spec that
// closes it: its given can name each of Boundary, its when names Command, and
// Findings are the lint findings that it closes, its own first when it has one.
// The then of a rejection gap can name each of Invariants; the then of an
// outcome gap is a list of events that holds Event and names only
// OutcomeEvents. An outcome gap of a command that no spec of its slice
// exercises carries the finding of spec/command-without-spec when the lint
// reports one for its command, and no finding otherwise. The spec of a view gap
// has no when and names View in its then. The spec of an automation gap names
// OnEvent in its when, or has no when when OnEvent is nil, and names the
// command of Automation in its then. No lint rule reports a view gap or an
// automation gap, so neither has a Command, Invariants or Findings.
type Gap struct {
	ast.SliceRef
	Kind          Kind
	Command       *ast.Command
	Invariants    []*ast.Invariant
	Boundary      []*ast.Event
	Findings      []*diagnostic.Entry
	ownFinding    *diagnostic.Entry
	Event         *ast.Event
	OutcomeEvents []*ast.Event
	View          *ast.View
	Automation    *ast.Automation
	OnEvent       *ast.Event
}

func (g Gap) When() (string, []*ast.Field) {
	switch {
	case g.Command != nil:
		return g.Command.Name, g.Command.Fields
	case g.OnEvent != nil:
		return g.OnEvent.Name, g.OnEvent.Fields
	}

	return "", nil
}

func (g Gap) ShownOpenByItsFindings() bool {
	return g.ownFinding != nil
}

// Gaps answers the gaps of model, slice by slice in source order.
func Gaps(model *ast.Model) []Gap {
	if model == nil {
		return nil
	}

	refs, gapsOfSlices := entryAndInvariantGaps(model)
	noRejectionPaths := make(map[*ast.Command]*diagnostic.Entry)
	for i, ref := range refs {
		for _, command := range ref.Slice.Commands {
			finding := linter.NoRejectionPath(model, command)
			if finding == nil {
				continue
			}
			noRejectionPaths[command] = finding
			invariants := ref.ScopeInvariants()
			if hasGapOfCommand(gapsOfSlices[i], command.Name) || len(invariants) == 0 {
				continue
			}
			gapsOfSlices[i] = append(gapsOfSlices[i], Gap{
				Kind:       NoRejectionPath,
				SliceRef:   ref,
				Command:    command,
				Invariants: slices.Clone(invariants),
				Boundary:   boundary(ref, command),
				Findings:   []*diagnostic.Entry{finding},
				ownFinding: finding,
			})
		}
	}
	for i, ref := range refs {
		gapsOfSlices[i] = append(gapsOfSlices[i], outcomeGaps(ref)...)
		gapsOfSlices[i] = append(gapsOfSlices[i], viewGaps(model, ref)...)
		gapsOfSlices[i] = append(gapsOfSlices[i], automationGaps(model, ref)...)
	}
	addFindingsOfCommands(gapsOfSlices, refs,
		func(command *ast.Command) *diagnostic.Entry { return noRejectionPaths[command] },
		func(gap Gap) bool { return gap.Kind.ThenForm() == RejectedForm })
	addFindingsOfCommands(gapsOfSlices, refs,
		func(command *ast.Command) *diagnostic.Entry { return linter.CommandWithoutSpec(model, command) },
		func(Gap) bool { return true })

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

func addFindingsOfCommands(gapsOfSlices [][]Gap, refs []ast.SliceRef, findingOf func(*ast.Command) *diagnostic.Entry, reaches func(Gap) bool) {
	findingOfCommand := make(map[*ast.Command]*diagnostic.Entry)
	findingsOfName := make(map[string][]*diagnostic.Entry)
	for _, ref := range refs {
		for _, command := range ref.Slice.Commands {
			if finding := findingOf(command); finding != nil {
				findingOfCommand[command] = finding
				findingsOfName[command.Name] = append(findingsOfName[command.Name], finding)
			}
		}
	}

	for _, gaps := range gapsOfSlices {
		for i := range gaps {
			if gaps[i].Command == nil || !reaches(gaps[i]) {
				continue
			}
			joined := append([]*diagnostic.Entry{findingOfCommand[gaps[i].Command]}, findingsOfName[gaps[i].Command.Name]...)
			for _, finding := range joined {
				if finding != nil && !slices.Contains(gaps[i].Findings, finding) {
					gaps[i].Findings = append(gaps[i].Findings, finding)
				}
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
			Boundary:   boundary(ref, command),
			Findings:   []*diagnostic.Entry{finding},
			ownFinding: finding,
		})
	}

	return gaps
}

func invariantGaps(ref ast.SliceRef, command *ast.Command) []Gap {
	var gaps []Gap
	for _, invariant := range ref.ScopeInvariants() {
		finding := linter.InvariantNeverExercised(ref.Context, ref.Aggregate, invariant)
		if finding == nil {
			continue
		}
		gaps = append(gaps, Gap{
			Kind:       InvariantNeverExercised,
			SliceRef:   ref,
			Command:    command,
			Invariants: []*ast.Invariant{invariant},
			Boundary:   boundary(ref, command),
			Findings:   []*diagnostic.Entry{finding},
			ownFinding: finding,
		})
	}

	return gaps
}

func boundary(ref ast.SliceRef, command *ast.Command) []*ast.Event {
	if ref.Aggregate != nil {
		return eventsOf(ref.Aggregate.Slices)
	}

	declared := eventsOf(ref.Context.AllSlices())
	if command.DecidesOn == nil {
		return declared
	}

	var events []*ast.Event
	for _, name := range command.DecidesOn.Events {
		if event := declaredEvent(declared, name); event != nil {
			events = append(events, event)
		}
	}

	return events
}

func eventsOf(scopeSlices []*ast.Slice) []*ast.Event {
	var events []*ast.Event
	for _, slice := range scopeSlices {
		for _, event := range slice.Events {
			if event.Name != "" {
				events = append(events, event)
			}
		}
		for _, translation := range slice.Translations {
			if translation.Event != nil && translation.Event.Name != "" {
				events = append(events, translation.Event)
			}
		}
	}
	slices.SortStableFunc(events, func(a, b *ast.Event) int {
		return a.NamePos.Compare(b.NamePos)
	})

	return events
}

func declaredEvent(declared []*ast.Event, name string) *ast.Event {
	index := slices.IndexFunc(declared, func(event *ast.Event) bool { return event.Name == name })
	if index < 0 {
		return nil
	}

	return declared[index]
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
	for _, invariant := range ref.ScopeInvariants() {
		if invariant.Name == name {
			return invariant
		}
	}

	return nil
}
