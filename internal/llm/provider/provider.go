package provider

import (
	"context"

	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/anthropic"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/llm/openai"
)

func Connect(_ context.Context, cfg config.Config) (llm.Model, error) {
	if cfg.Provider == config.ProviderOpenAI {
		adapter, err := openai.New(openai.Settings{
			APIKey:        cfg.APIKey,
			Endpoint:      cfg.Endpoint,
			DefaultModel:  cfg.Model,
			CheapModel:    cfg.CheapModel,
			DefaultEffort: cfg.Effort,
		})
		if err != nil {
			return nil, err
		}
		return adapter, nil
	}
	adapter, err := anthropic.New(anthropic.Settings{
		APIKey:        cfg.APIKey,
		DefaultModel:  cfg.Model,
		CheapModel:    cfg.CheapModel,
		DefaultEffort: cfg.Effort,
		Endpoint:      cfg.Endpoint,
	})
	if err != nil {
		return nil, err
	}
	return adapter, nil
}
