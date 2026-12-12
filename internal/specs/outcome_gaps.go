package specs

import (
	"slices"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/linter"
)

func outcomeGaps(ref ast.SliceRef) []Gap {
	declared := eventsOf(ref.Context.AllSlices())
	var gaps []Gap
	for _, flow := range ref.Slice.Flows {
		finding := linter.OutcomeWithoutSpec(ref.Slice, flow)
		if finding == nil && exercisedIn(ref.Slice, flow.CommandName) {
			continue
		}
		command := declaredCommand(ref.Context, flow.CommandName)
		event := declaredEvent(declared, flow.EventName)
		if command == nil || event == nil {
			continue
		}
		gap := Gap{
			Kind:          OutcomeWithoutSpec,
			SliceRef:      ref,
			Command:       command,
			Boundary:      boundary(ref, command),
			Event:         event,
			OutcomeEvents: outcomeEvents(ref.Slice, command.Name, declared),
		}
		if finding != nil {
			gap.Findings = []*diagnostic.Entry{finding}
			gap.ownFinding = finding
		}
		gaps = append(gaps, gap)
	}

	return append(gaps, translationGaps(ref)...)
}

func translationGaps(ref ast.SliceRef) []Gap {
	var gaps []Gap
	for _, translation := range ref.Slice.Translations {
		if translation.Event == nil || translation.Event.Name == "" || exercisedIn(ref.Slice, translation.Command) || hasEventEntry(ref.Slice, translation.Command) {
			continue
		}
		command := declaredCommand(ref.Context, translation.Command)
		if command == nil {
			continue
		}
		gaps = append(gaps, Gap{
			Kind:          OutcomeWithoutSpec,
			SliceRef:      ref,
			Command:       command,
			Boundary:      boundary(ref, command),
			Event:         translation.Event,
			OutcomeEvents: []*ast.Event{translation.Event},
		})
	}

	return gaps
}

func outcomeEvents(slice *ast.Slice, commandName string, declared []*ast.Event) []*ast.Event {
	var events []*ast.Event
	for _, flow := range slice.Flows {
		if flow.CommandName != commandName {
			continue
		}
		if event := declaredEvent(declared, flow.EventName); event != nil {
			events = append(events, event)
		}
	}

	return events
}

func exercisedIn(slice *ast.Slice, commandName string) bool {
	return slices.ContainsFunc(slice.Specs, func(spec *ast.Spec) bool {
		return spec.When != nil && spec.When.Name == commandName
	})
}

func hasEventEntry(slice *ast.Slice, commandName string) bool {
	return slices.ContainsFunc(slice.Flows, func(flow *ast.Flow) bool {
		return flow.CommandName == commandName
	})
}
