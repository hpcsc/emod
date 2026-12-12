package generate

import (
	"context"

	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/repair"
)

const (
	draftEffort      = llm.EffortHigh
	draftMaxAttempts = 4
)

type DraftRequest struct {
	Description string
	Effort      llm.Effort
	MaxAttempts int
}

type Draft struct {
	Source      string
	Converged   bool
	Attempts    int
	Diagnostics []*diagnostic.Entry
	Usage       llm.Usage
}

type Attempt struct {
	Number      int
	MaxAttempts int
	Diagnostics []*diagnostic.Entry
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

func DraftModel(ctx context.Context, model llm.Model, request DraftRequest, opts ...Option) (Draft, error) {
	settings := options{progress: func(Attempt) {}}
	for _, opt := range opts {
		opt(&settings)
	}

	effort := request.Effort
	if effort == llm.EffortUnset {
		effort = draftEffort
	}
	maxAttempts := request.MaxAttempts
	if maxAttempts == 0 {
		maxAttempts = draftMaxAttempts
	}

	outcome, err := repair.Generate(ctx, model, llm.GenerateRequest{
		System:   draftPrompt(),
		Messages: []llm.Message{{Role: "user", Content: draftTurn(request)}},
		Effort:   effort,
	}, maxAttempts, repair.WithProgress(func(attempt repair.Attempt) {
		settings.progress(Attempt{Number: attempt.Number, MaxAttempts: attempt.MaxAttempts, Diagnostics: attempt.Diagnostics})
	}))
	if err != nil {
		return Draft{Usage: outcome.Usage}, err
	}

	return Draft{
		Source:      outcome.Source,
		Converged:   outcome.Converged,
		Attempts:    outcome.Attempts,
		Diagnostics: outcome.Diagnostics,
		Usage:       outcome.Usage,
	}, nil
}
