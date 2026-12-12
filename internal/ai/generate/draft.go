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

func DraftModel(ctx context.Context, model llm.Model, request DraftRequest) (Draft, error) {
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
	}, maxAttempts)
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
