package suggest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/repair"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/specs"
	"github.com/hpcsc/emod/internal/textdiff"
)

var ErrUnknownSlice = errors.New("the model declares no slice with that name")

type Request struct {
	Source              string
	Filename            string
	Slices              []string
	MaxAttemptsPerSlice int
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

type Attempt struct {
	Slice          string
	GapCount       int
	Number         int
	MaxAttempts    int
	Closed         int
	Added          []*diagnostic.Entry
	UnusableReason string
}

type Option func(*options)

type options struct {
	progress func(Attempt)
}

func WithProgress(report func(Attempt)) Option {
	return func(o *options) {
		o.progress = report
	}
}

func Specs(ctx context.Context, model llm.Model, effort llm.Effort, request Request, opts ...Option) (Result, error) {
	settings := options{progress: func(Attempt) {}}
	for _, opt := range opts {
		opt(&settings)
	}

	if request.MaxAttemptsPerSlice < 1 {
		return Result{}, fmt.Errorf("the attempt bound of each slice must be at least 1, got %d", request.MaxAttemptsPerSlice)
	}
	if _, parseDiagnostics := oracle.Parse(request.Source, request.Filename); len(parseDiagnostics) > 0 {
		return Result{}, fmt.Errorf("the source does not parse:\n%s", strings.Join(linesOf(parseDiagnostics), "\n"))
	}
	parsed, diagnostics := oracle.Run(request.Source, request.Filename)
	if err := unknownSlice(parsed, request.Slices); err != nil {
		return Result{}, err
	}

	var result Result
	suggested := make(map[ast.Position][]*ast.Spec)
	for _, gaps := range groupBySlice(withoutOutcomeGapsOfUnexercisedCommands(specs.Gaps(parsed))) {
		if len(request.Slices) > 0 && !slices.Contains(request.Slices, gaps.Slice.Name) {
			continue
		}
		sliceResult, err := suggestFor(ctx, model, effort, request, gaps, diagnostics, settings.progress)
		result.Usage = result.Usage.Add(sliceResult.Usage)
		if err != nil {
			return Result{Usage: result.Usage}, fmt.Errorf("slice %q: %w", gaps.Slice.Name, err)
		}
		result.Slices = append(result.Slices, sliceResult)
		if sliceResult.Converged {
			suggested[gaps.Slice.NamePos] = sliceResult.Specs
		}
	}

	if len(suggested) > 0 {
		result.Source = withSpecs(request, suggested)
		result.Diff = textdiff.Unified(request.Source, result.Source)
	}
	return result, nil
}

func suggestFor(ctx context.Context, model llm.Model, effort llm.Effort, request Request, gaps sliceGaps, diagnostics []*diagnostic.Entry, progress func(Attempt)) (SliceResult, error) {
	var suggested []*ast.Spec
	assemble := func(text string) (string, error) {
		decoded, err := decodeAnswer(text)
		if err != nil {
			return "", err
		}
		if suggested, err = decoded.specsFor(gaps); err != nil {
			return "", err
		}
		return withSpecs(request, map[ast.Position][]*ast.Spec{gaps.Slice.NamePos: suggested}), nil
	}
	report := func(attempt repair.Attempt) {
		reported := Attempt{
			Slice:          gaps.Slice.Name,
			GapCount:       len(gaps.numbered),
			Number:         attempt.Number,
			MaxAttempts:    attempt.MaxAttempts,
			UnusableReason: attempt.UnusableReason,
		}
		if attempt.UnusableReason == "" {
			reported.Closed = gaps.closed(attempt.Diagnostics)
			reported.Added = diagnostic.WithFilename(diagnostic.Added(gaps.findings(), attempt.Diagnostics), request.Filename)
		}
		progress(reported)
	}

	outcome, err := repair.Generate(ctx, model, llm.GenerateRequest{
		System:   systemPrompt(gaps),
		Messages: []llm.Message{{Role: "user", Content: userTurn(request.Source, gaps)}},
		Schema:   schemaOf(gaps),
		Effort:   effort,
	}, request.MaxAttemptsPerSlice,
		repair.WithBaseline(diagnostic.Removed(diagnostics, gaps.findings())),
		repair.WithAssemble(assemble),
		repair.WithProgress(report))

	result := SliceResult{
		Name:      gaps.Slice.Name,
		Gaps:      gaps.plain(),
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
		result.Diagnostics = diagnostic.WithFilename(outcome.Diagnostics, request.Filename)
	}
	return result, nil
}

func withoutOutcomeGapsOfUnexercisedCommands(gaps []specs.Gap) []specs.Gap {
	return slices.DeleteFunc(gaps, func(gap specs.Gap) bool {
		return gap.Kind == specs.OutcomeWithoutSpec && !slices.ContainsFunc(gap.Findings, func(finding *diagnostic.Entry) bool {
			return finding.RuleName == "spec/outcome-without-spec"
		})
	})
}

func unknownSlice(model *ast.Model, names []string) error {
	declared := make(map[string]bool)
	for _, slice := range model.AllSlices() {
		declared[slice.Name] = true
	}
	for _, name := range names {
		if !declared[name] {
			return fmt.Errorf("%w: %q", ErrUnknownSlice, name)
		}
	}

	return nil
}

func linesOf(entries []*diagnostic.Entry) []string {
	var lines []string
	for _, entry := range entries {
		lines = append(lines, entry.String())
	}

	return lines
}

func withSpecs(request Request, suggested map[ast.Position][]*ast.Spec) string {
	model, _ := oracle.Parse(request.Source, request.Filename)
	for _, slice := range model.AllSlices() {
		slice.Specs = append(slice.Specs, suggested[slice.NamePos]...)
	}
	return formatter.Format(model)
}
