package specs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/hpcsc/emod/internal/ast"
)

type answer struct {
	Specs []answerSpec `json:"specs"`
}

type answerSpec struct {
	Gap   int             `json:"gap"`
	Name  string          `json:"name"`
	Given []answerElement `json:"given"`
	When  answerElement   `json:"when"`
	Then  answerOutcome   `json:"then"`
}

type answerElement struct {
	Name    string                     `json:"name"`
	Payload map[string]json.RawMessage `json:"payload"`
}

type answerOutcome struct {
	Rejected string `json:"rejected"`
}

func decodeAnswer(text string) (answer, error) {
	var decoded answer
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		return answer{}, fmt.Errorf("the answer is not JSON in the form of the request: %w", err)
	}

	return decoded, nil
}

func (a answer) specsFor(slice sliceGaps) ([]*ast.Spec, error) {
	suggested := make([]*ast.Spec, 0, len(a.Specs))
	for _, spec := range a.Specs {
		gap := slice.gap(spec.Gap)
		given := make([]*ast.SpecElement, 0, len(spec.Given))
		for _, element := range spec.Given {
			event := gap.Boundary[slices.IndexFunc(gap.Boundary, func(event *ast.Event) bool { return event.Name == element.Name })]
			given = append(given, element.specElement(event.Fields))
		}
		suggested = append(suggested, &ast.Spec{
			Name:  spec.Name,
			Given: given,
			When:  spec.When.specElement(gap.Command.Fields),
			Then:  &ast.ThenRejected{InvariantName: spec.Then.Rejected},
		})
	}

	return suggested, nil
}

func (e answerElement) specElement(declared []*ast.Field) *ast.SpecElement {
	element := &ast.SpecElement{Name: e.Name}
	for _, name := range e.payloadOrder(declared) {
		if field := e.payloadField(name); field != nil {
			element.Payload = append(element.Payload, field)
		}
	}

	return element
}

func (e answerElement) payloadOrder(declared []*ast.Field) []string {
	var order, undeclared []string
	for _, field := range declared {
		if _, stated := e.Payload[field.Name]; stated {
			order = append(order, field.Name)
		}
	}
	for name := range e.Payload {
		if !slices.ContainsFunc(declared, func(field *ast.Field) bool { return field.Name == name }) {
			undeclared = append(undeclared, name)
		}
	}
	slices.Sort(undeclared)

	return append(order, undeclared...)
}

func (e answerElement) payloadField(name string) *ast.PayloadField {
	value := bytes.TrimSpace(e.Payload[name])
	switch {
	case string(value) == "null":
		return nil
	case value[0] == '"':
		var text string
		_ = json.Unmarshal(value, &text)
		return &ast.PayloadField{Name: name, Value: text, Kind: ast.StringLiteral}
	case string(value) == "true" || string(value) == "false":
		return &ast.PayloadField{Name: name, Value: string(value), Kind: ast.BooleanLiteral}
	case bytes.ContainsRune(value, '.'):
		return &ast.PayloadField{Name: name, Value: string(value), Kind: ast.DecimalLiteral}
	default:
		return &ast.PayloadField{Name: name, Value: string(value), Kind: ast.IntegerLiteral}
	}
}

func schemaOf(slice sliceGaps) json.RawMessage {
	numbers := make([]int, 0, len(slice.gaps))
	for _, gap := range slice.gaps {
		numbers = append(numbers, gap.Number)
	}
	var commands, events []any
	for _, command := range slice.commands() {
		commands = append(commands, elementSchema(command.Name, command.Fields))
	}
	for _, event := range slice.events() {
		events = append(events, elementSchema(event.Name, event.Fields))
	}
	var invariants []string
	for _, invariant := range slice.invariants() {
		invariants = append(invariants, invariant.Name)
	}

	var givenItems any = false
	if len(events) > 0 {
		givenItems = map[string]any{"anyOf": events}
	}

	spec := objectSchema(map[string]any{
		"gap":   map[string]any{"type": "integer", "enum": numbers},
		"name":  map[string]any{"type": "string"},
		"given": map[string]any{"type": "array", "items": givenItems},
		"when":  map[string]any{"anyOf": commands},
		"then":  objectSchema(map[string]any{"rejected": map[string]any{"type": "string", "enum": invariants}}),
	})
	encoded, err := json.Marshal(objectSchema(map[string]any{"specs": map[string]any{"type": "array", "items": spec}}))
	if err != nil {
		panic(fmt.Sprintf("the schema of an answer does not encode: %v", err))
	}

	return encoded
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
