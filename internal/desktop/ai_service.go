package desktop

import (
	"encoding/json"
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
