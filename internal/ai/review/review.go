package review

import (
	"context"
	"encoding/json"
	"fmt"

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
	Confidence float64
	Direction  string
	Evidence   string
}

type findingsOutput struct {
	Findings []json.RawMessage `json:"findings"`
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
	return Report{Findings: []Finding{}, Usage: response.Usage}, nil
}
