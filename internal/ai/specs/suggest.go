package specs

import (
	"context"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/repair"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/specs"
	"github.com/hpcsc/emod/internal/textdiff"
)

type Request struct {
	Source      string
	Filename    string
	MaxAttempts int
}

type Result struct {
	Slices []SliceResult
	Source string
	Diff   string
	Usage  llm.Usage
}

type SliceResult struct {
	Name        string
	Gaps        []specs.Gap
	Specs       []*ast.Spec
	Converged   bool
	Attempts    int
	Diagnostics []*diagnostic.Entry
	Usage       llm.Usage
}

func Suggest(ctx context.Context, model llm.Model, effort llm.Effort, request Request) (Result, error) {
	parsed, diagnostics := oracle.Run(request.Source, request.Filename)

	var result Result
	suggested := make(map[ast.Position][]*ast.Spec)
	for _, slice := range groupBySlice(specs.Gaps(parsed)) {
		sliceResult, err := suggestFor(ctx, model, effort, request, slice, diagnostics)
		result.Usage = result.Usage.Add(sliceResult.Usage)
		if err != nil {
			return Result{Usage: result.Usage}, err
		}
		result.Slices = append(result.Slices, sliceResult)
		if sliceResult.Converged {
			suggested[slice.Slice.NamePos] = sliceResult.Specs
		}
	}

	if len(suggested) > 0 {
		result.Source = withSpecs(request, suggested)
		result.Diff = textdiff.Unified(request.Source, result.Source)
	}
	return result, nil
}

func suggestFor(ctx context.Context, model llm.Model, effort llm.Effort, request Request, slice sliceGaps, diagnostics []*diagnostic.Entry) (SliceResult, error) {
	var suggested []*ast.Spec
	assemble := func(text string) (string, error) {
		decoded, err := decodeAnswer(text)
		if err != nil {
			return "", err
		}
		if suggested, err = decoded.specsFor(slice); err != nil {
			return "", err
		}
		return withSpecs(request, map[ast.Position][]*ast.Spec{slice.Slice.NamePos: suggested}), nil
	}

	outcome, err := repair.Generate(ctx, model, llm.GenerateRequest{
		System:   systemPrompt(slice),
		Messages: []llm.Message{{Role: "user", Content: userTurn(request.Source, slice)}},
		Schema:   schemaOf(slice),
		Effort:   effort,
	}, request.MaxAttempts, repair.WithBaseline(diagnostic.Removed(diagnostics, slice.findings())), repair.WithAssemble(assemble))

	result := SliceResult{
		Name:      slice.Slice.Name,
		Gaps:      slice.specGaps(),
		Converged: outcome.Converged,
		Attempts:  outcome.Attempts,
		Usage:     outcome.Usage,
	}
	if err != nil {
		return result, err
	}
	if outcome.Converged {
		result.Specs = suggested
	} else {
		result.Diagnostics = relabeled(outcome.Diagnostics, request.Filename)
	}
	return result, nil
}

func withSpecs(request Request, suggested map[ast.Position][]*ast.Spec) string {
	model, _ := oracle.Parse(request.Source, request.Filename)
	for _, slice := range model.AllSlices() {
		slice.Specs = append(slice.Specs, suggested[slice.NamePos]...)
	}
	return formatter.Format(model)
}

func relabeled(entries []*diagnostic.Entry, filename string) []*diagnostic.Entry {
	var named []*diagnostic.Entry
	for _, entry := range entries {
		copied := *entry
		copied.Filename = filename
		named = append(named, &copied)
	}
	return named
}
