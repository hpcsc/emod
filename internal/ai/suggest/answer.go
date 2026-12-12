package suggest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/hpcsc/emod/internal/ast"
)

type answer struct {
	Specs []answerSpec `json:"specs"`
}

type answerSpec struct {
	GapNumber int             `json:"gap"`
	Name      string          `json:"name"`
	Given     []answerElement `json:"given"`
	When      answerElement   `json:"when"`
	Then      answerOutcome   `json:"then"`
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

func (a answer) specsFor(gaps sliceGaps) ([]*ast.Spec, error) {
	namesByGapNumber := make(map[int]string, len(a.Specs))
	suggested := make([]*ast.Spec, 0, len(a.Specs))
	for _, spec := range a.Specs {
		gap, found := gaps.gap(spec.GapNumber)
		if !found {
			return nil, fmt.Errorf("spec %q names gap %d, which the slice does not have", spec.Name, spec.GapNumber)
		}
		if other, taken := namesByGapNumber[spec.GapNumber]; taken {
			return nil, fmt.Errorf("spec %q and spec %q both name gap %d", other, spec.Name, spec.GapNumber)
		}
		namesByGapNumber[spec.GapNumber] = spec.Name

		built, err := spec.specFor(gap)
		if err != nil {
			return nil, err
		}
		suggested = append(suggested, built)
	}

	return suggested, nil
}

func (s answerSpec) specFor(gap numberedGap) (*ast.Spec, error) {
	if strings.TrimSpace(s.Name) == "" {
		return nil, fmt.Errorf("the spec of gap %d has no name", gap.Number)
	}
	if s.When.Name != gap.Command.Name {
		return nil, fmt.Errorf("spec %q names %s in when, which is not %s, the command of gap %d", s.Name, s.When.Name, gap.Command.Name, gap.Number)
	}
	if !slices.ContainsFunc(gap.Invariants, func(invariant *ast.Invariant) bool { return invariant.Name == s.Then.Rejected }) {
		return nil, fmt.Errorf("spec %q names %s in rejected, which is not an invariant of gap %d", s.Name, s.Then.Rejected, gap.Number)
	}

	given := make([]*ast.SpecElement, 0, len(s.Given))
	for _, element := range s.Given {
		index := slices.IndexFunc(gap.Boundary, func(event *ast.Event) bool { return event.Name == element.Name })
		if index < 0 {
			return nil, fmt.Errorf("spec %q names %s in given, which is not an event of the boundary of gap %d", s.Name, element.Name, gap.Number)
		}
		event, err := element.specElement(s.Name, gap.Boundary[index].Fields)
		if err != nil {
			return nil, err
		}
		given = append(given, event)
	}
	when, err := s.When.specElement(s.Name, gap.Command.Fields)
	if err != nil {
		return nil, err
	}

	return &ast.Spec{Name: s.Name, Given: given, When: when, Then: &ast.ThenRejected{InvariantName: s.Then.Rejected}}, nil
}

func (e answerElement) specElement(specName string, declared []*ast.Field) (*ast.SpecElement, error) {
	element := &ast.SpecElement{Name: e.Name}
	for _, name := range e.payloadOrder(declared) {
		field, err := e.payloadField(specName, name)
		if err != nil {
			return nil, err
		}
		if field != nil {
			element.Payload = append(element.Payload, field)
		}
	}

	return element, nil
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

func (e answerElement) payloadField(specName, name string) (*ast.PayloadField, error) {
	value := bytes.TrimSpace(e.Payload[name])
	switch {
	case string(value) == "null":
		return nil, nil
	case value[0] == '"':
		var text string
		_ = json.Unmarshal(value, &text)
		return &ast.PayloadField{Name: name, Value: text, Kind: ast.StringLiteral}, nil
	case string(value) == "true" || string(value) == "false":
		return &ast.PayloadField{Name: name, Value: string(value), Kind: ast.BooleanLiteral}, nil
	case value[0] == '{' || value[0] == '[':
		return nil, fmt.Errorf("spec %q states %s of %s as a value that is not a string, a number, a boolean or null", specName, name, e.Name)
	case bytes.ContainsRune(value, '.'):
		return &ast.PayloadField{Name: name, Value: string(value), Kind: ast.DecimalLiteral}, nil
	default:
		return &ast.PayloadField{Name: name, Value: string(value), Kind: ast.IntegerLiteral}, nil
	}
}
