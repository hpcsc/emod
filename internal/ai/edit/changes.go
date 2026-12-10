package edit

import (
	"slices"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/hpcsc/emod/internal/ast"
)

const (
	added   = "added"
	removed = "removed"
	changed = "changed"
)

type Change struct {
	Action  string
	Kind    string
	Name    string
	InFocus bool
}

type Focus struct {
	Kind string
	Name string
}

var withoutPositions = cmpopts.IgnoreTypes(ast.Position{}, []ast.Position{})

type identity struct {
	kind       string
	name       string
	context    string
	aggregate  string
	slice      string
	occurrence int
}

type element struct {
	identity
	pos     ast.Position
	content any
}

func Changes(before, after *ast.Model, focus *Focus) []Change {
	old := elements(before)
	unmatched := make(map[identity]element, len(old))
	for _, e := range old {
		unmatched[e.identity] = e
	}

	var changes []Change
	for _, e := range elements(after) {
		match, ok := unmatched[e.identity]
		delete(unmatched, e.identity)
		switch {
		case !ok:
			changes = append(changes, Change{Action: added, Kind: e.kind, Name: e.name, InFocus: true})
		case !cmp.Equal(match.content, e.content, withoutPositions):
			changes = append(changes, Change{Action: changed, Kind: e.kind, Name: e.name, InFocus: true})
		}
	}
	for _, e := range old {
		if _, ok := unmatched[e.identity]; ok {
			changes = append(changes, Change{Action: removed, Kind: e.kind, Name: e.name, InFocus: true})
		}
	}
	return changes
}

func elements(model *ast.Model) []element {
	var list []element
	add := func(id identity, pos ast.Position, content any) {
		list = append(list, element{identity: id, pos: pos, content: content})
	}

	for _, screen := range model.Screens {
		add(identity{}.named("screen", screen.Name), screen.NamePos, screen)
	}
	for _, ctx := range model.Contexts {
		in := identity{context: ctx.Name}
		ownContent := *ctx
		ownContent.Invariants, ownContent.Aggregates, ownContent.Slices = nil, nil, nil
		add(in.named("context", ctx.Name), ctx.NamePos, ownContent)
		for _, invariant := range ctx.Invariants {
			add(in.named("invariant", invariant.Name), invariant.NamePos, invariant)
		}
		for _, aggregate := range ctx.Aggregates {
			ownContent := *aggregate
			ownContent.Invariants, ownContent.Slices = nil, nil
			add(in.named("aggregate", aggregate.Name), aggregate.NamePos, ownContent)
			inAggregate := in
			inAggregate.aggregate = aggregate.Name
			for _, invariant := range aggregate.Invariants {
				add(inAggregate.named("invariant", invariant.Name), invariant.NamePos, invariant)
			}
		}
	}
	for _, ref := range model.SliceRefs() {
		in := identity{context: ref.Context.Name}
		if ref.Aggregate != nil {
			in.aggregate = ref.Aggregate.Name
		}
		ownContent := *ref.Slice
		ownContent.Commands, ownContent.Events, ownContent.Views = nil, nil, nil
		ownContent.Automations, ownContent.Translations, ownContent.Specs = nil, nil, nil
		add(in.named("slice", ref.Slice.Name), ref.Slice.NamePos, ownContent)

		in.slice = ref.Slice.Name
		for _, command := range ref.Slice.Commands {
			add(in.named("command", command.Name), command.NamePos, command)
		}
		for _, event := range ref.Slice.Events {
			add(in.named("event", event.Name), event.NamePos, event)
		}
		for _, view := range ref.Slice.Views {
			add(in.named("view", view.Name), view.NamePos, view)
		}
		for _, automation := range ref.Slice.Automations {
			add(in.named("automation", automation.Name), automation.NamePos, automation)
		}
		for _, translation := range ref.Slice.Translations {
			ownContent := *translation
			ownContent.Event = nil
			add(in.named("translation", translation.Name), translation.NamePos, ownContent)
			if translation.Event != nil {
				add(in.named("event", translation.Event.Name), translation.Event.NamePos, translation.Event)
			}
		}
		for _, spec := range ref.Slice.Specs {
			add(in.named("spec", spec.Name), spec.NamePos, spec)
		}
	}

	slices.SortStableFunc(list, func(a, b element) int {
		return a.pos.Compare(b.pos)
	})
	seen := make(map[identity]int, len(list))
	for i := range list {
		id := list[i].identity
		list[i].occurrence = seen[id]
		seen[id]++
	}
	return list
}

func (id identity) named(kind, name string) identity {
	id.kind = kind
	id.name = name
	return id
}
