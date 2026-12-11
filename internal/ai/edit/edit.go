package edit

import (
	"context"
	"fmt"
	"strings"

	"github.com/hpcsc/emod/internal/ai/dcb"
	"github.com/hpcsc/emod/internal/ai/grounding"
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/repair"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/pipeline"
	"github.com/hpcsc/emod/internal/textdiff"
)

const maxAttempts = 4

const editPrompt = `The user gives you an emod model and an instruction. Make the smallest change to the model that does the instruction. Keep each other line of the model as it is: its names, its order, its comments and its layout. Do not correct a diagnostic that the model already has, unless the instruction asks for it.

Answer with the whole changed emod source in one fenced code block. Outside that block, write the assumptions that you made and the questions that the instruction leaves open, in short sentences. Do this in each answer, also in an answer to a report of the checks. When you have no assumption and no question, write nothing outside the block.`

type Request struct {
	Instruction  string
	Source       string
	Filename     string
	Focus        *Focus
	ConvertToDCB string
}

type Proposal struct {
	Source    string
	Diff      string
	Changes   []Change
	Added     []*diagnostic.Entry
	Removed   []*diagnostic.Entry
	Converged bool
	Attempts  int
	Notes     string
	Usage     llm.Usage
}

type Attempt struct {
	Number      int
	MaxAttempts int
	Added       []*diagnostic.Entry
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

func Propose(ctx context.Context, model llm.Model, effort llm.Effort, request Request, opts ...Option) (Proposal, error) {
	settings := options{progress: func(Attempt) {}}
	for _, opt := range opts {
		opt(&settings)
	}

	sent, baseline := oracle.Run(request.Source, request.Filename)
	outcome, err := repair.Generate(ctx, model, llm.GenerateRequest{
		System:   systemPrompt(sent, request),
		Messages: []llm.Message{{Role: "user", Content: userTurn(request)}},
		Effort:   effort,
	}, maxAttempts, repair.WithBaseline(baseline), repair.WithProgress(func(attempt repair.Attempt) {
		settings.progress(Attempt{Number: attempt.Number, MaxAttempts: attempt.MaxAttempts, Added: relabeled(attempt.Diagnostics, request.Filename)})
	}))
	if err != nil {
		return Proposal{Usage: outcome.Usage}, err
	}

	var removed []*diagnostic.Entry
	if strings.TrimSpace(outcome.Source) != "" {
		removed = diagnostic.Removed(baseline, oracle.Check(outcome.Source, request.Filename))
	}
	proposed, _ := oracle.Parse(outcome.Source, request.Filename)

	return Proposal{
		Source:    outcome.Source,
		Diff:      textdiff.Unified(request.Source, outcome.Source),
		Changes:   Changes(sent, proposed, request.Focus),
		Added:     relabeled(outcome.Diagnostics, request.Filename),
		Removed:   removed,
		Converged: outcome.Converged,
		Attempts:  outcome.Attempts,
		Notes:     outcome.Notes(),
		Usage:     outcome.Usage,
	}, nil
}

func systemPrompt(model *ast.Model, request Request) string {
	system := grounding.Text() + "\n"
	if dcbPrompt := dcb.SystemPrompt(model, request.ConvertToDCB); dcbPrompt != "" {
		system += dcbPrompt + "\n"
	}
	return system + editPrompt
}

func userTurn(request Request) string {
	var builder strings.Builder
	if export, err := pipeline.RunPipelineExportJSON(request.Source, request.Filename); err == nil {
		fmt.Fprintf(&builder, "The JSON export of the model, with the diagnostics that the checks report for it now:\n\n```json\n%s\n```\n\n", export)
	}
	fmt.Fprintf(&builder, "The emod source of the model:\n\n```hcl\n%s\n```\n\n", strings.TrimSuffix(request.Source, "\n"))
	fmt.Fprintf(&builder, "The instruction:\n\n%s\n", request.Instruction)
	if request.Focus != nil {
		fmt.Fprintf(&builder, "\nThe user selected the %s %s in the diagram. The instruction is about that element.\n", request.Focus.Kind, request.Focus.Name)
	}
	return builder.String()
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
