package specs

import (
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/linter"
)

func outcomeGaps(ref ast.SliceRef) []Gap {
	declared := eventsOf(ref.Context.AllSlices())
	var gaps []Gap
	for _, flow := range ref.Slice.Flows {
		finding := linter.OutcomeWithoutSpec(ref.Slice, flow)
		if finding == nil {
			continue
		}
		command := declaredCommand(ref.Context, flow.CommandName)
		event := declaredEvent(declared, flow.EventName)
		if command == nil || event == nil {
			continue
		}
		gaps = append(gaps, Gap{
			Kind:          OutcomeWithoutSpec,
			SliceRef:      ref,
			Command:       command,
			Boundary:      boundary(ref, command),
			Findings:      []*diagnostic.Entry{finding},
			Event:         event,
			OutcomeEvents: outcomeEvents(ref.Slice, command.Name, declared),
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
