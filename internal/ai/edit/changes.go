package edit

import (
	"slices"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/hpcsc/emod/internal/ast"
)

const (
	actionAdded   = "added"
	actionRemoved = "removed"
	actionChanged = "changed"
)

const (
	screen = "screen"
	shows  = "shows"
)

var withoutPositions = cmpopts.IgnoreTypes(ast.Position{}, []ast.Position{})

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

func (f *Focus) scope(declared []element) func(element) bool {
	everything := func(element) bool { return true }
	if f == nil {
		return everything
	}

	contexts := map[string]bool{}
	for _, e := range declared {
		if e.kind == f.Kind && e.name == f.Name || f.Kind == shows && e.showsScreen(f.Name) {
			contexts[e.context] = true
		}
	}
	switch {
	case len(contexts) == 0:
		return everything
	case f.Kind == screen:
		return func(e element) bool { return e.kind == screen && e.name == f.Name }
	case f.Kind == shows:
		return func(e element) bool { return contexts[e.context] || e.kind == screen && e.name == f.Name }
	default:
		return func(e element) bool { return contexts[e.context] }
	}
}

type identity struct {
	kind       string
	name       string
	context    string
	aggregate  string
	slice      string
	occurrence int
}

func (id identity) named(kind, name string) identity {
	id.kind = kind
	id.name = name
	return id
}

type element struct {
	identity
	pos     ast.Position
	content any
}

func (e element) showsScreen(name string) bool {
	slice, _ := e.content.(ast.Slice)
	for _, appearance := range slice.Appearances {
		if appearance.Screen == name {
			return true
		}
	}
	return false
}

func Changes(before, after *ast.Model, focus *Focus) []Change {
	old := elements(before)
	unmatched := make(map[identity]element, len(old))
	for _, e := range old {
		unmatched[e.identity] = e
	}
	inFocus := focus.scope(old)

	var changes []Change
	for _, e := range elements(after) {
		match, ok := unmatched[e.identity]
		delete(unmatched, e.identity)
		switch {
		case !ok:
			changes = append(changes, Change{Action: actionAdded, Kind: e.kind, Name: e.name, InFocus: inFocus(e)})
		case !cmp.Equal(match.content, e.content, withoutPositions):
			changes = append(changes, Change{Action: actionChanged, Kind: e.kind, Name: e.name, InFocus: inFocus(e)})
		}
	}
	for _, e := range old {
		if _, ok := unmatched[e.identity]; ok {
			changes = append(changes, Change{Action: actionRemoved, Kind: e.kind, Name: e.name, InFocus: inFocus(e)})
		}
	}
	return changes
}

func elements(model *ast.Model) []element {
	var list []element
	add := func(id identity, pos ast.Position, content any) {
		list = append(list, element{identity: id, pos: pos, content: content})
	}

	for _, declared := range model.Screens {
		add(identity{}.named(screen, declared.Name), declared.NamePos, declared)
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
