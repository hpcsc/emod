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
			Boundary: subscribedEvents(boundaryScopes(model, ref), view),
			View:     view,
		})
	}

	return gaps
}

func automationGaps(model *ast.Model, ref ast.SliceRef) []Gap {
	if len(ref.Slice.Specs) > 0 {
		return nil
	}

	var gaps []Gap
	for _, automation := range ref.Slice.Automations {
		wakesOnEvent := automation.OnEvent != ""
		if automation.Name == "" || wakesOnEvent == (automation.Schedule != "") || !declaresCommand(model, automation.Command) {
			continue
		}
		onEvent := resolvedEvent(eventScopes(model, ref.Context), automation.OnEvent)
		if wakesOnEvent && onEvent == nil {
			continue
		}
		gap := Gap{Kind: AutomationWithoutSpec, SliceRef: ref, Automation: automation, OnEvent: onEvent}
		if view := resolvedView(model, ref.Context, automation.Reads); view != nil {
			gap.Boundary = subscribedEvents(boundaryScopes(model, ref), view)
		}
		gaps = append(gaps, gap)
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

func boundaryScopes(model *ast.Model, ref ast.SliceRef) [][]*ast.Event {
	if ref.Aggregate != nil {
		return [][]*ast.Event{eventsOf(ref.Aggregate.Slices)}
	}

	return eventScopes(model, ref.Context)
}

func eventScopes(model *ast.Model, context *ast.Context) [][]*ast.Event {
	var scopes [][]*ast.Event
	for _, scope := range lookupContexts(model, context) {
		scopes = append(scopes, eventsOf(scope.AllSlices()))
	}

	return scopes
}

func lookupContexts(model *ast.Model, context *ast.Context) []*ast.Context {
	return slices.Concat([]*ast.Context{context}, model.Contexts)
}

func resolvedEvent(scopes [][]*ast.Event, name string) *ast.Event {
	for _, scope := range scopes {
		if event := declaredEvent(scope, name); event != nil {
			return event
		}
	}

	return nil
}

func resolvedView(model *ast.Model, context *ast.Context, name string) *ast.View {
	if name == "" {
		return nil
	}
	for _, scope := range lookupContexts(model, context) {
		for _, slice := range scope.AllSlices() {
			for _, view := range slice.Views {
				if view.Name == name {
					return view
				}
			}
		}
	}

	return nil
}

func declaresCommand(model *ast.Model, name string) bool {
	return slices.ContainsFunc(model.Contexts, func(context *ast.Context) bool { return declaredCommand(context, name) != nil })
}
