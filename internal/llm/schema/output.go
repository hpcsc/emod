package schema

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
)

var ErrNotConforming = errors.New("the structured output does not conform to the request schema")

type Output struct {
	document map[string]any
	resolved *jsonschema.Resolved
}

func Parse(raw json.RawMessage) (*Output, error) {
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, fmt.Errorf("the request schema is not a valid JSON Schema: %w", err)
	}
	if document == nil {
		return nil, errors.New("the request schema is not a valid JSON Schema: it is null")
	}

	var schema jsonschema.Schema
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, fmt.Errorf("the request schema is not a valid JSON Schema: %w", err)
	}

	resolved, err := schema.Resolve(nil)
	if err != nil {
		return nil, fmt.Errorf("the request schema is not a valid JSON Schema: %w", err)
	}

	return &Output{document: document, resolved: resolved}, nil
}

func (s *Output) Document() map[string]any {
	return s.document
}

func (s *Output) Check(text string) error {
	var instance any
	if err := json.Unmarshal([]byte(text), &instance); err != nil {
		return notConformingError{summary: "the structured output is not JSON", cause: err}
	}

	if err := s.resolved.Validate(instance); err != nil {
		return notConformingError{summary: ErrNotConforming.Error(), cause: err}
	}

	return nil
}

type notConformingError struct {
	summary string
	cause   error
}

func (e notConformingError) Error() string {
	return e.summary + ": " + e.cause.Error()
}

func (e notConformingError) Is(target error) bool {
	return target == ErrNotConforming
}

func (e notConformingError) Unwrap() error {
	return e.cause
}
