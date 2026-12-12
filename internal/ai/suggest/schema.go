package suggest

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/specs"
)

func schemaOf(gaps sliceGaps) json.RawMessage {
	numbers := make([]int, 0, len(gaps.numbered))
	for _, gap := range gaps.numbered {
		numbers = append(numbers, gap.Number)
	}
	var events []any
	for _, event := range gaps.boundary() {
		events = append(events, elementSchema(event.Name, event.Fields))
	}
	var givenItems any = false
	if len(events) > 0 {
		givenItems = map[string]any{"anyOf": events}
	}

	spec := objectSchema(map[string]any{
		"gap":   map[string]any{"type": "integer", "enum": numbers},
		"name":  map[string]any{"type": "string"},
		"given": map[string]any{"type": "array", "items": givenItems},
		"when":  whenSchema(gaps),
		"then":  thenSchema(gaps),
	})
	encoded, err := json.Marshal(objectSchema(map[string]any{"specs": map[string]any{"type": "array", "items": spec}}))
	if err != nil {
		panic(fmt.Sprintf("the schema of an answer does not encode: %v", err))
	}

	return encoded
}

func whenSchema(gaps sliceGaps) map[string]any {
	choices := make([]any, 0, len(gaps.numbered))
	var named []string
	var noWhen bool
	for _, gap := range gaps.numbered {
		name, fields := gap.When()
		switch {
		case name == "":
			noWhen = true
		case !slices.Contains(named, name):
			named = append(named, name)
			choices = append(choices, elementSchema(name, fields))
		}
	}
	if noWhen {
		choices = append(choices, map[string]any{"type": "null"})
	}

	return map[string]any{"anyOf": choices}
}

func thenSchema(gaps sliceGaps) map[string]any {
	var forms []any
	if gaps.asksFor(specs.RejectedForm) {
		var names []string
		for _, invariant := range gaps.invariants() {
			names = append(names, invariant.Name)
		}
		forms = append(forms, objectSchema(map[string]any{"rejected": map[string]any{"type": "string", "enum": names}}))
	}
	if gaps.asksFor(specs.EventsForm) {
		var elements []any
		for _, event := range gaps.outcomeEvents() {
			elements = append(elements, elementSchema(event.Name, event.Fields))
		}
		forms = append(forms, objectSchema(map[string]any{"events": map[string]any{"type": "array", "items": map[string]any{"anyOf": elements}}}))
	}
	if gaps.asksFor(specs.ViewForm) {
		names := make([]string, 0, len(gaps.numbered))
		for _, view := range gaps.views() {
			names = append(names, view.Name)
		}
		forms = append(forms, objectSchema(map[string]any{"view": map[string]any{"type": "string", "enum": names}}))
	}
	if gaps.asksFor(specs.CommandForm) {
		forms = append(forms, objectSchema(map[string]any{"command": map[string]any{"type": "string", "enum": gaps.issuedCommands()}}))
	}
	if len(forms) == 1 {
		return forms[0].(map[string]any)
	}

	return map[string]any{"anyOf": forms}
}

func elementSchema(name string, fields []*ast.Field) map[string]any {
	payload := make(map[string]any, len(fields))
	for _, field := range fields {
		payload[field.Name] = map[string]any{"type": literalTypes(field.Type)}
	}

	return objectSchema(map[string]any{
		"name":    map[string]any{"type": "string", "enum": []string{name}},
		"payload": objectSchema(payload),
	})
}

func literalTypes(fieldType string) []string {
	switch fieldType {
	case "string", "date", "timestamp", "uuid":
		return []string{"string", "null"}
	case "int":
		return []string{"integer", "null"}
	case "decimal":
		return []string{"number", "null"}
	case "bool":
		return []string{"boolean", "null"}
	default:
		return []string{"string", "number", "boolean", "null"}
	}
}

func objectSchema(properties map[string]any) map[string]any {
	required := slices.AppendSeq(make([]string, 0, len(properties)), maps.Keys(properties))
	slices.Sort(required)

	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             required,
		"additionalProperties": false,
	}
}
