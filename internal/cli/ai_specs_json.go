package cli

import (
	"encoding/json"
	"os"

	"github.com/hpcsc/emod/internal/ai/suggest"
	"github.com/hpcsc/emod/internal/llm"
)

type specsDocument struct {
	Configured bool                `json:"configured"`
	Notice     string              `json:"notice,omitempty"`
	Slices     []sliceResultRecord `json:"slices"`
	Source     string              `json:"source"`
	Diff       string              `json:"diff"`
	Usage      usageRecord         `json:"usage"`
}

func specsDocumentOf(result suggest.Result, notice string) specsDocument {
	document := specsDocument{
		Configured: true,
		Notice:     notice,
		Slices:     make([]sliceResultRecord, 0, len(result.Slices)),
		Source:     result.Source,
		Diff:       result.Diff,
		Usage:      usageRecordOf(result.Usage),
	}
	for _, slice := range result.Slices {
		document.Slices = append(document.Slices, sliceResultRecordOf(slice))
	}

	return document
}

type sliceResultRecord struct {
	Name      string      `json:"name"`
	Converged bool        `json:"converged"`
	Attempts  int         `json:"attempts"`
	Usage     usageRecord `json:"usage"`
}

func sliceResultRecordOf(slice suggest.SliceResult) sliceResultRecord {
	return sliceResultRecord{
		Name:      slice.Name,
		Converged: slice.Converged,
		Attempts:  slice.Attempts,
		Usage:     usageRecordOf(slice.Usage),
	}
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
