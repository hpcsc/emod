package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/pipeline"
)

const (
	checkPrompt  = "Say hello in five words or fewer."
	checkTimeout = 2 * time.Minute

	shortestAPIKeyToHide = 8
)

type AIService struct {
	getenv  func(string) string
	connect func(context.Context, config.Config) (llm.Model, error)
}

func NewAIService(getenv func(string) string, connect func(context.Context, config.Config) (llm.Model, error)) *AIService {
	return &AIService{
		getenv: getenv,
		connect: func(ctx context.Context, cfg config.Config) (llm.Model, error) {
			model, err := connect(ctx, cfg)
			if err != nil {
				return nil, apiKey(cfg.APIKey).hideInError(err)
			}
			return apiKeyHidingModel{model: model, apiKey: apiKey(cfg.APIKey)}, nil
		},
	}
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
	saved, err := s.settingsIn(request)
	if err != nil {
		return pipeline.ErrorJSON("reading the settings to save: " + err.Error())
	}

	path, err := config.Path()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	keys, err := s.keyStore()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	if _, err := config.ResolveSettings(saved, s.getenv, keys); err != nil {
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

	keys, err := s.keyStore()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	cfg, err := config.ResolveSettings(read, s.getenv, keys)
	configured := !errors.Is(err, config.ErrNotConfigured)
	if configured && err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	sources, err := config.APIKeySources(s.getenv, keys, read.Endpoint.Value)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	if !configured {
		b, _ := json.Marshal(status{APIKeySources: sources})
		return string(b)
	}

	b, _ := json.Marshal(status{
		Configured:    true,
		Provider:      cfg.Provider,
		Model:         cfg.Model,
		Host:          cfg.Host(),
		TestedTier:    cfg.InTestedTier(),
		APIKeySources: sources,
	})

	return string(b)
}

func (s *AIService) CheckSettings(ctx context.Context, request string) string {
	requested, err := s.settingsIn(request)
	if err != nil {
		return pipeline.ErrorJSON("reading the settings to check: " + err.Error())
	}

	keys, err := s.keyStore()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	cfg, err := config.ResolveSettings(requested, s.getenv, keys)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	if err := config.RequireAPIKey(cfg, keys); err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	model, err := s.connect(ctx, cfg)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	if err := ctx.Err(); err != nil {
		return pipeline.ErrorJSON("the check stopped before its request: " + err.Error())
	}

	response, err := model.Generate(ctx, llm.GenerateRequest{
		Messages: []llm.Message{{Role: "user", Content: checkPrompt}},
	})
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return pipeline.ErrorJSON(fmt.Sprintf("the provider did not answer in %s", checkTimeout))
	}
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	b, _ := json.Marshal(check{
		Text:         response.Text,
		InputTokens:  response.Usage.InputTokens,
		OutputTokens: response.Usage.OutputTokens,
	})

	return string(b)
}

func (s *AIService) settingsIn(request string) (config.Settings, error) {
	var values settings
	decoder := json.NewDecoder(strings.NewReader(request))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&values); err != nil {
		return config.Settings{}, err
	}

	return config.Settings{
		Provider:   config.Setting{Value: values.Provider.Value},
		Endpoint:   config.Setting{Value: values.Endpoint.Value},
		Model:      config.Setting{Value: values.Model.Value},
		CheapModel: config.Setting{Value: values.CheapModel.Value},
		Effort:     config.Setting{Value: values.Effort.Value},
	}.WithVariables(s.getenv), nil
}

func (s *AIService) keyStore() (config.KeyStore, error) {
	path, err := config.CredentialsPath()
	if err != nil {
		return config.KeyStore{}, err
	}

	return config.NewKeyStore(s.getenv, path)
}

func (s *AIService) readSettings() (config.Settings, error) {
	path, err := config.Path()
	if err != nil {
		return config.Settings{}, err
	}

	return config.ReadSettings(s.getenv, path)
}

type apiKey string

func (k apiKey) hideIn(text string) string {
	if len(k) < shortestAPIKeyToHide {
		return text
	}

	return strings.ReplaceAll(text, string(k), "[API key]")
}

func (k apiKey) hideInError(err error) error {
	if err == nil {
		return nil
	}

	return errors.New(k.hideIn(err.Error()))
}

type apiKeyHidingModel struct {
	model  llm.Model
	apiKey apiKey
}

func (m apiKeyHidingModel) Generate(ctx context.Context, request llm.GenerateRequest) (llm.Response, error) {
	response, err := m.model.Generate(ctx, request)
	response.Text = m.apiKey.hideIn(response.Text)

	return response, m.apiKey.hideInError(err)
}

var _ llm.Model = apiKeyHidingModel{}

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
	Configured    bool              `json:"configured"`
	Provider      string            `json:"provider"`
	Model         string            `json:"model"`
	Host          string            `json:"host"`
	TestedTier    bool              `json:"tested_tier"`
	APIKeySources map[string]string `json:"api_key_sources"`
}

type check struct {
	Text         string `json:"text"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
}
