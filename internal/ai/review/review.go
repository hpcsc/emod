package review

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/export"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/oracle"
)

type Report struct {
	Findings []Finding
	Usage    llm.Usage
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

func (o findingsOutput) findingsIn(model *ast.Model, filename string) []Finding {
	findings := []Finding{}
	for _, found := range o.Findings {
		position, ok := found.Element.PositionIn(model)
		if !ok {
			continue
		}
		findings = append(findings, found.at(position, filename))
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

func (f outputFinding) at(position ast.Position, filename string) Finding {
	severity := diagnostic.Warning
	if f.Severity == "info" {
		severity = diagnostic.Info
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
	}
}

func Review(ctx context.Context, model llm.Model, source string, filename string) (Report, error) {
	parsed, _ := oracle.Parse(source, filename)
	exported, err := export.ExportJSON(parsed)
	if err != nil {
		return Report{}, err
	}
	response, err := model.Generate(ctx, llm.GenerateRequest{
		System:   systemPrompt(),
		Messages: []llm.Message{{Role: "user", Content: userTurn(source, string(exported), oracle.Check(source, filename))}},
		Effort:   llm.EffortHigh,
	})
	if err != nil {
		return Report{Usage: response.Usage}, err
	}
	var output findingsOutput
	if err := json.Unmarshal([]byte(response.Text), &output); err != nil {
		return Report{Usage: response.Usage}, fmt.Errorf("the answer of the model is not a list of findings: %w", err)
	}
	return Report{Findings: output.findingsIn(parsed, filename), Usage: response.Usage}, nil
}
