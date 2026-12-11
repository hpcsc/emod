package review

import (
	"slices"

	"github.com/hpcsc/emod/internal/ast"
)

type Element struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

func (e Element) PositionIn(model *ast.Model) (ast.Position, bool) {
	if e.Name == "" {
		return ast.Position{}, false
	}
	named := slices.DeleteFunc(declarations(model), func(d declaration) bool { return d.kind != e.Kind || d.name != e.Name })
	if e.Scope != "" {
		named = e.inScope(named)
	}
	if len(named) != 1 {
		return ast.Position{}, false
	}
	return named[0].position, true
}

func (e Element) inScope(named []declaration) []declaration {
	declared := slices.DeleteFunc(slices.Clone(named), func(d declaration) bool { return d.declaredIn != e.Scope })
	if len(declared) > 0 {
		return declared
	}
	return slices.DeleteFunc(named, func(d declaration) bool { return !slices.Contains(d.heldIn, e.Scope) })
}

type declaration struct {
	kind       string
	name       string
	position   ast.Position
	declaredIn string
	heldIn     []string
}

func declarations(model *ast.Model) []declaration {
	var all []declaration
	add := func(kind, name string, position ast.Position, declaredIn string, heldIn ...string) {
		all = append(all, declaration{kind: kind, name: name, position: position, declaredIn: declaredIn, heldIn: heldIn})
	}

	for _, context := range model.Contexts {
		add(kindContext, context.Name, context.NamePos, "")
		for _, invariant := range context.Invariants {
			add(kindInvariant, invariant.Name, invariant.NamePos, context.Name)
		}
		for _, aggregate := range context.Aggregates {
			add(kindAggregate, aggregate.Name, aggregate.NamePos, context.Name)
			for _, invariant := range aggregate.Invariants {
				add(kindInvariant, invariant.Name, invariant.NamePos, aggregate.Name, context.Name)
			}
		}
	}
	for _, ref := range model.SliceRefs() {
		slice := ref.Slice
		holders := []string{ref.Context.Name}
		if ref.Aggregate != nil {
			holders = []string{ref.Aggregate.Name, ref.Context.Name}
		}
		add(kindSlice, slice.Name, slice.NamePos, holders[0], holders[1:]...)
		for _, command := range slice.Commands {
			add(kindCommand, command.Name, command.NamePos, slice.Name, holders...)
		}
		for _, event := range slice.Events {
			add(kindEvent, event.Name, event.NamePos, slice.Name, holders...)
		}
		for _, view := range slice.Views {
			add(kindView, view.Name, view.NamePos, slice.Name, holders...)
		}
		for _, automation := range slice.Automations {
			add(kindAutomation, automation.Name, automation.NamePos, slice.Name, holders...)
		}
		for _, translation := range slice.Translations {
			add(kindTranslation, translation.Name, translation.NamePos, slice.Name, holders...)
			if translation.Event != nil {
				add(kindEvent, translation.Event.Name, translation.Event.NamePos, slice.Name, holders...)
			}
		}
		for _, spec := range slice.Specs {
			add(kindSpec, spec.Name, spec.NamePos, slice.Name, holders...)
		}
	}
	return all
}
