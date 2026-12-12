package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/hpcsc/emod/internal/ai/suggest"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/export"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/specs"
)

type specsDocument struct {
	Configured bool                `json:"configured"`
	Notice     string              `json:"notice,omitempty"`
	Slices     []sliceResultRecord `json:"slices"`
	Source     string              `json:"source"`
	Diff       string              `json:"diff"`
	Usage      usageRecord         `json:"usage"`
	Written    bool                `json:"written,omitempty"`
	Error      string              `json:"error,omitempty"`
}

func specsDocumentOf(result suggest.Result, notice string) (specsDocument, error) {
	document := specsDocument{
		Configured: true,
		Notice:     notice,
		Slices:     make([]sliceResultRecord, 0, len(result.Slices)),
		Source:     result.Source,
		Diff:       result.Diff,
		Usage:      usageRecordOf(result.Usage),
	}
	for _, slice := range result.Slices {
		record, err := sliceResultRecordOf(slice)
		if err != nil {
			return specsDocument{}, err
		}
		document.Slices = append(document.Slices, record)
	}

	return document, nil
}

type sliceResultRecord struct {
	Name        string              `json:"name"`
	Gaps        []gapRecord         `json:"gaps"`
	Specs       []specRecord        `json:"specs"`
	Converged   bool                `json:"converged"`
	Attempts    int                 `json:"attempts"`
	Diagnostics []diagnostic.Record `json:"diagnostics"`
	Usage       usageRecord         `json:"usage"`
}

func sliceResultRecordOf(slice suggest.SliceResult) (sliceResultRecord, error) {
	record := sliceResultRecord{
		Name:        slice.Name,
		Specs:       make([]specRecord, 0, len(slice.Specs)),
		Converged:   slice.Converged,
		Attempts:    slice.Attempts,
		Diagnostics: diagnostic.Records(slice.Diagnostics),
		Usage:       usageRecordOf(slice.Usage),
	}
	for _, gap := range slice.Gaps {
		record.Gaps = append(record.Gaps, gapRecordOf(gap))
	}
	for _, spec := range slice.Specs {
		data, err := export.ExportSpecJSON(spec)
		if err != nil {
			return sliceResultRecord{}, fmt.Errorf("spec %q of slice %q: %w", spec.Name, slice.Name, err)
		}
		record.Specs = append(record.Specs, specRecord{Spec: data, Source: formatter.FormatSpec(spec)})
	}

	return record, nil
}

type gapRecord struct {
	Kind          specs.Kind          `json:"kind"`
	Slice         string              `json:"slice"`
	Context       string              `json:"context"`
	Aggregate     string              `json:"aggregate"`
	Command       string              `json:"command,omitempty"`
	Invariants    []string            `json:"invariants,omitempty"`
	Event         string              `json:"event,omitempty"`
	OutcomeEvents []string            `json:"outcome_events,omitempty"`
	View          string              `json:"view,omitempty"`
	Automation    string              `json:"automation,omitempty"`
	OnEvent       string              `json:"on_event,omitempty"`
	Boundary      []string            `json:"boundary"`
	Findings      []diagnostic.Record `json:"findings"`
}

func gapRecordOf(gap specs.Gap) gapRecord {
	record := gapRecord{
		Kind:     gap.Kind,
		Slice:    gap.Slice.Name,
		Context:  gap.Context.Name,
		Boundary: make([]string, 0, len(gap.Boundary)),
		Findings: diagnostic.Records(gap.Findings),
	}
	if gap.Aggregate != nil {
		record.Aggregate = gap.Aggregate.Name
	}
	if gap.Command != nil {
		record.Command = gap.Command.Name
	}
	for _, invariant := range gap.Invariants {
		record.Invariants = append(record.Invariants, invariant.Name)
	}
	if gap.Event != nil {
		record.Event = gap.Event.Name
	}
	for _, event := range gap.OutcomeEvents {
		record.OutcomeEvents = append(record.OutcomeEvents, event.Name)
	}
	if gap.View != nil {
		record.View = gap.View.Name
	}
	if gap.Automation != nil {
		record.Automation = gap.Automation.Name
	}
	if gap.OnEvent != nil {
		record.OnEvent = gap.OnEvent.Name
	}
	for _, event := range gap.Boundary {
		record.Boundary = append(record.Boundary, event.Name)
	}

	return record
}

type specRecord struct {
	Spec   json.RawMessage `json:"spec"`
	Source string          `json:"source"`
}

type usageRecord struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

func usageRecordOf(usage llm.Usage) usageRecord {
	return usageRecord{InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens}
}

type setupDocument struct {
	Configured bool   `json:"configured"`
	Setup      string `json:"setup"`
}

func printSpecsDocument(document any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(document)
}
