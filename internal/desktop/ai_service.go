package desktop

import (
	"encoding/json"
	"errors"
	"strings"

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
	read, err := s.readSettings()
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

func (s *AIService) SaveSettings(request string) string {
	var values settings
	decoder := json.NewDecoder(strings.NewReader(request))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&values); err != nil {
		return pipeline.ErrorJSON("reading the settings to save: " + err.Error())
	}

	path, err := config.Path()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	saved := config.Settings{
		Provider:   config.Setting{Value: values.Provider.Value},
		Endpoint:   config.Setting{Value: values.Endpoint.Value},
		Model:      config.Setting{Value: values.Model.Value},
		CheapModel: config.Setting{Value: values.CheapModel.Value},
		Effort:     config.Setting{Value: values.Effort.Value},
	}.WithVariables(s.getenv)
	if _, err := config.ResolveSettings(saved, s.getenv); err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	if err := config.WriteSettings(path, saved); err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	return s.Settings()
}

func (s *AIService) Status() string {
	read, err := s.readSettings()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	cfg, err := config.ResolveSettings(read, s.getenv)
	if errors.Is(err, config.ErrNotConfigured) {
		b, _ := json.Marshal(status{})
		return string(b)
	}
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	b, _ := json.Marshal(status{
		Configured:   true,
		Provider:     cfg.Provider,
		Model:        cfg.Model,
		Host:         cfg.Host(),
		TestedTier:   cfg.InTestedTier(),
		APIKeySource: cfg.APIKeySource,
	})

	return string(b)
}

func (s *AIService) readSettings() (config.Settings, error) {
	path, err := config.Path()
	if err != nil {
		return config.Settings{}, err
	}

	return config.ReadSettings(s.getenv, path)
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

type status struct {
	Configured   bool   `json:"configured"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Host         string `json:"host"`
	TestedTier   bool   `json:"tested_tier"`
	APIKeySource string `json:"api_key_source"`
}
