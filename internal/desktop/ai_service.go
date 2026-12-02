package desktop

import (
	"encoding/json"

	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/pipeline"
)

type AIService struct {
	getenv func(string) string
}

func NewAIService(getenv func(string) string) *AIService {
	return &AIService{getenv: getenv}
}

func (s *AIService) Settings() string {
	path, err := config.Path()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	read, err := config.ReadSettings(s.getenv, path)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	b, _ := json.Marshal(settings{
		Provider:   setting(read.Provider),
		Endpoint:   setting(read.Endpoint),
		Model:      setting(read.Model),
		CheapModel: setting(read.CheapModel),
		Effort:     setting(read.Effort),
	})

	return string(b)
}

type setting struct {
	Value    string            `json:"value"`
	Variable string            `json:"variable"`
	Default  string            `json:"default"`
	Defaults map[string]string `json:"defaults"`
}

type settings struct {
	Provider   setting `json:"provider"`
	Endpoint   setting `json:"endpoint"`
	Model      setting `json:"model"`
	CheapModel setting `json:"cheap_model"`
	Effort     setting `json:"effort"`
}
