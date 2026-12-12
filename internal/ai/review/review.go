package review

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/export"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/schema"
	"github.com/hpcsc/emod/internal/oracle"
)

type Report struct {
	Findings       []Finding
	Usage          llm.Usage
	Threshold      float64
	BelowThreshold int
}

type Finding struct {
	diagnostic.Entry
	Element    Element
	Confidence float64
	Direction  string
	Evidence   string
}

type findingsOutput struct {
	Findings []outputFinding `json:"findings"`
}

func findingsOutputIn(text string) (findingsOutput, error) {
	form, err := schema.Parse(findingsSchema())
	if err != nil {
		return findingsOutput{}, err
	}
	if err := form.Check(text); err != nil {
		return findingsOutput{}, err
	}
	var output findingsOutput
	if err := json.Unmarshal([]byte(text), &output); err != nil {
		return findingsOutput{}, err
	}
	return output, nil
}

func (o findingsOutput) findingsIn(model *ast.Model, filename string) []Finding {
	findings := []Finding{}
	for _, found := range o.Findings {
		if finding, ok := found.findingIn(model, filename); ok {
			findings = append(findings, finding)
		}
	}
	slices.SortStableFunc(findings, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})
	return findings
}

type outputFinding struct {
	RuleID     string  `json:"rule_id"`
	Message    string  `json:"message"`
	Element    Element `json:"element"`
	Severity   string  `json:"severity"`
	Confidence float64 `json:"confidence"`
	Direction  string  `json:"direction"`
	Evidence   string  `json:"evidence"`
}

func (f outputFinding) findingIn(model *ast.Model, filename string) (Finding, bool) {
	severity, ok := f.severity()
	if !ok || !f.hasReviewRule() || !f.hasConfidenceInRange() {
		return Finding{}, false
	}
	position, ok := f.Element.PositionIn(model)
	if !ok {
		return Finding{}, false
	}
	return Finding{
		Entry: diagnostic.Entry{
			Filename: filename,
			Line:     position.Line,
			Column:   position.Column,
			Message:  f.Message,
			Severity: severity,
			RuleName: f.RuleID,
		},
		Element:    f.Element,
		Confidence: f.Confidence,
		Direction:  f.Direction,
		Evidence:   f.Evidence,
	}, true
}

func (f outputFinding) severity() (diagnostic.Severity, bool) {
	if f.Severity == "error" {
		return diagnostic.Warning, true
	}
	for _, known := range severities {
		if known.name == f.Severity {
			return known.severity, true
		}
	}
	return 0, false
}

func (f outputFinding) hasReviewRule() bool {
	return slices.ContainsFunc(reviewRules, func(rule struct{ id, meaning string }) bool { return rule.id == f.RuleID })
}

func (f outputFinding) hasConfidenceInRange() bool {
	return f.Confidence >= 0 && f.Confidence <= 1
}

type ParseError struct {
	Diagnostics []*diagnostic.Entry
}

func (e *ParseError) Error() string {
	lines := make([]string, len(e.Diagnostics))
	for i, entry := range e.Diagnostics {
		lines[i] = entry.String()
	}
	return strings.Join(lines, "\n")
}

func Review(ctx context.Context, model llm.Model, source string, filename string, opts ...Option) (Report, error) {
	settings := options{threshold: defaultThreshold}
	for _, opt := range opts {
		opt(&settings)
	}
	if err := settings.checkThreshold(); err != nil {
		return Report{}, err
	}

	parsed, diagnostics := oracle.Parse(source, filename)
	if len(diagnostics) > 0 {
		return Report{}, &ParseError{Diagnostics: diagnostics}
	}
	exported, err := export.ExportJSON(parsed)
	if err != nil {
		return Report{}, err
	}
	response, err := model.Generate(ctx, llm.GenerateRequest{
		System:   systemPrompt(),
		Messages: []llm.Message{{Role: "user", Content: userTurn(source, string(exported), oracle.Check(source, filename))}},
		Schema:   findingsSchema(),
		Effort:   llm.EffortHigh,
	})
	if err != nil {
		return Report{Usage: response.Usage}, err
	}
	output, err := findingsOutputIn(response.Text)
	if err != nil {
		return Report{Usage: response.Usage}, fmt.Errorf("the answer of the model is not a list of findings: %w", err)
	}
	findings, belowThreshold := settings.dropBelowThreshold(output.findingsIn(parsed, filename))
	return Report{Findings: withoutLintRepeats(findings, parsed), Usage: response.Usage, Threshold: settings.threshold, BelowThreshold: belowThreshold}, nil
}

func findingsSchema() json.RawMessage {
	object := func(properties map[string]any) map[string]any {
		return map[string]any{
			"type":                 "object",
			"properties":           properties,
			"required":             slices.Sorted(maps.Keys(properties)),
			"additionalProperties": false,
		}
	}
	text := map[string]any{"type": "string"}
	element := object(map[string]any{"kind": text, "name": text, "scope": text})
	finding := object(map[string]any{
		"rule_id":    text,
		"message":    text,
		"element":    element,
		"severity":   text,
		"confidence": map[string]any{"type": "number"},
		"direction":  text,
		"evidence":   text,
	})
	document, _ := json.Marshal(object(map[string]any{"findings": map[string]any{"type": "array", "items": finding}}))
	return document
}
