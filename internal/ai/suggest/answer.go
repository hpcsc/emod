package suggest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/specs"
)

type answer struct {
	Specs []answerSpec `json:"specs"`
}

type answerSpec struct {
	GapNumber int             `json:"gap"`
	Name      string          `json:"name"`
	Given     []answerElement `json:"given"`
	When      *answerElement  `json:"when"`
	Then      answerThen      `json:"then"`
}

type answerElement struct {
	Name    string                     `json:"name"`
	Payload map[string]json.RawMessage `json:"payload"`
}

type answerThen struct {
	Rejected string          `json:"rejected"`
	Events   []answerElement `json:"events"`
	View     string          `json:"view"`
	Command  string          `json:"command"`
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
	var withNoSpec []string
	for _, gap := range gaps.numbered {
		if _, given := namesByGapNumber[gap.Number]; !given && !gap.ShownOpenByItsFindings() {
			withNoSpec = append(withNoSpec, fmt.Sprintf("gap %d", gap.Number))
		}
	}
	if len(withNoSpec) > 0 {
		return nil, fmt.Errorf("the answer gives %s no spec; the check cannot see such a gap open, so each answer must give it a spec", strings.Join(withNoSpec, " and "))
	}

	return suggested, nil
}

func (s answerSpec) specFor(gap numberedGap) (*ast.Spec, error) {
	if strings.TrimSpace(s.Name) == "" {
		return nil, fmt.Errorf("the spec of gap %d has no name", gap.Number)
	}
	when, err := s.whenFor(gap)
	if err != nil {
		return nil, err
	}
	then, err := s.thenFor(gap)
	if err != nil {
		return nil, err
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

	return &ast.Spec{Name: s.Name, Given: given, When: when, Then: then}, nil
}

func (s answerSpec) whenFor(gap numberedGap) (*ast.SpecElement, error) {
	name, fields := gap.When()
	if name == "" {
		if s.When != nil {
			return nil, fmt.Errorf("spec %q names %s in when, but the spec of gap %d has no when", s.Name, s.When.Name, gap.Number)
		}
		return nil, nil
	}
	if s.When == nil {
		return nil, fmt.Errorf("spec %q has no when, but gap %d needs %s in when", s.Name, gap.Number, name)
	}
	if s.When.Name != name {
		return nil, fmt.Errorf("spec %q names %s in when, which is not %s, the when of gap %d", s.Name, s.When.Name, name, gap.Number)
	}

	return s.When.specElement(s.Name, fields)
}

func (s answerSpec) thenFor(gap numberedGap) (ast.ThenClause, error) {
	switch gap.Kind.ThenForm() {
	case specs.RejectedForm:
		return s.rejectedFor(gap)
	case specs.EventsForm:
		return s.eventsFor(gap)
	case specs.ViewForm:
		return s.viewFor(gap)
	case specs.CommandForm:
		return s.commandFor(gap)
	}

	return nil, fmt.Errorf("gap %d is of the kind %s, which has no form of then", gap.Number, gap.Kind)
}

func (s answerSpec) rejectedFor(gap numberedGap) (*ast.ThenRejected, error) {
	if s.Then.Events != nil {
		return nil, fmt.Errorf("spec %q states a list of events in then, but gap %d needs a rejection by one of its invariants", s.Name, gap.Number)
	}
	if s.Then.Rejected == "" {
		return nil, fmt.Errorf("spec %q states no rejection in then, but gap %d needs a rejection by one of its invariants", s.Name, gap.Number)
	}
	if !slices.ContainsFunc(gap.Invariants, func(invariant *ast.Invariant) bool { return invariant.Name == s.Then.Rejected }) {
		return nil, fmt.Errorf("spec %q names %s in rejected, which is not an invariant of gap %d", s.Name, s.Then.Rejected, gap.Number)
	}

	return &ast.ThenRejected{InvariantName: s.Then.Rejected}, nil
}

func (s answerSpec) eventsFor(gap numberedGap) (*ast.ThenEvents, error) {
	if s.Then.Events == nil {
		return nil, fmt.Errorf("spec %q states no list of events in then, but gap %d needs a list of events that holds %s", s.Name, gap.Number, gap.Event.Name)
	}

	events := make([]*ast.SpecElement, 0, len(s.Then.Events))
	for _, element := range s.Then.Events {
		index := slices.IndexFunc(gap.OutcomeEvents, func(event *ast.Event) bool { return event.Name == element.Name })
		if index < 0 {
			return nil, fmt.Errorf("spec %q names %s in then, which is not an event that %s produces in gap %d", s.Name, element.Name, gap.Command.Name, gap.Number)
		}
		event, err := element.specElement(s.Name, gap.OutcomeEvents[index].Fields)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if !slices.ContainsFunc(events, func(event *ast.SpecElement) bool { return event.Name == gap.Event.Name }) {
		return nil, fmt.Errorf("spec %q does not state %s in then, the event of gap %d", s.Name, gap.Event.Name, gap.Number)
	}

	return &ast.ThenEvents{Events: events}, nil
}

func (s answerSpec) viewFor(gap numberedGap) (*ast.ThenView, error) {
	if s.Then.View == "" {
		return nil, fmt.Errorf("spec %q states no view in then, but gap %d needs its view %s", s.Name, gap.Number, gap.View.Name)
	}
	if s.Then.View != gap.View.Name {
		return nil, fmt.Errorf("spec %q names %s in view, which is not %s, the view of gap %d", s.Name, s.Then.View, gap.View.Name, gap.Number)
	}

	return &ast.ThenView{ViewName: gap.View.Name}, nil
}

func (s answerSpec) commandFor(gap numberedGap) (*ast.ThenCommand, error) {
	if s.Then.Command == "" {
		return nil, fmt.Errorf("spec %q states no command in then, but gap %d needs %s, the command that %s issues", s.Name, gap.Number, gap.Automation.Command, gap.Automation.Name)
	}
	if s.Then.Command != gap.Automation.Command {
		return nil, fmt.Errorf("spec %q names %s in command, which is not %s, the command that %s issues in gap %d", s.Name, s.Then.Command, gap.Automation.Command, gap.Automation.Name, gap.Number)
	}

	return &ast.ThenCommand{CommandName: gap.Automation.Command}, nil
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
