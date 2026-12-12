package specs

import (
	"slices"

	"github.com/hpcsc/emod/internal/ast"
)

func viewGaps(model *ast.Model, ref ast.SliceRef) []Gap {
	if len(ref.Slice.Specs) > 0 {
		return nil
	}

	var gaps []Gap
	for _, view := range ref.Slice.Views {
		if view.Name == "" {
			continue
		}
		gaps = append(gaps, Gap{
			Kind:     ViewWithoutSpec,
			SliceRef: ref,
			Boundary: subscribedEvents(eventScopes(model, ref), view),
			View:     view,
		})
	}

	return gaps
}

func subscribedEvents(scopes [][]*ast.Event, view *ast.View) []*ast.Event {
	var events []*ast.Event
	for _, name := range view.Subscribes {
		if event := resolvedEvent(scopes, name); event != nil && !slices.Contains(events, event) {
			events = append(events, event)
		}
	}

	return events
}

func eventScopes(model *ast.Model, ref ast.SliceRef) [][]*ast.Event {
	if ref.Aggregate != nil {
		return [][]*ast.Event{eventsOf(ref.Aggregate.Slices)}
	}

	scopes := [][]*ast.Event{eventsOf(ref.Context.AllSlices())}
	for _, context := range model.Contexts {
		scopes = append(scopes, eventsOf(context.AllSlices()))
	}

	return scopes
}

func resolvedEvent(scopes [][]*ast.Event, name string) *ast.Event {
	for _, scope := range scopes {
		if event := declaredEvent(scope, name); event != nil {
			return event
		}
	}

	return nil
}
