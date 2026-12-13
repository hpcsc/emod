package desktop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hpcsc/emod/internal/ai/ask"
	"github.com/hpcsc/emod/internal/ai/edit"
	"github.com/hpcsc/emod/internal/ai/generate"
	"github.com/hpcsc/emod/internal/ai/review"
	"github.com/hpcsc/emod/internal/arrange"
	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/diagram"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/pipeline"
)

const (
	checkPrompt      = "Say hello in five words or fewer."
	checkTimeout     = 2 * time.Minute
	editTimeout      = 10 * time.Minute
	askTimeout       = 5 * time.Minute
	reviewTimeout    = 5 * time.Minute
	questionsTimeout = 5 * time.Minute
	draftTimeout     = 10 * time.Minute

	shortestAPIKeyToHide = 8
)

// AIMenu is the AI menu that the shell supplies, because a native menu needs a
// GUI framework and this package links none. NewAIService calls Show before the
// app runs, and each write of the AI configuration calls it from a binding call.
type AIMenu interface {
	Show(configured bool)
	SetUndoAvailable(available bool)
}

// The shell supplies AIProgressListener, because the page is reachable only
// through a GUI framework and this package links none.
type AIProgressListener interface {
	AttemptEnded(report string)
}

type AIService struct {
	getenv   func(string) string
	connect  func(context.Context, config.Config) (llm.Model, error)
	menu     AIMenu
	progress AIProgressListener
	// a channel and not a sync.Mutex, because synctest sees a writer that waits on a channel as blocked
	writing chan struct{}
}

// NewAIService shows the menu whether AI is configured before it returns, so a
// menu built before the app runs already hides its items. A nil menu is shown
// nothing, and a nil listener hears nothing.
func NewAIService(getenv func(string) string, connect func(context.Context, config.Config) (llm.Model, error), menu AIMenu, progress AIProgressListener) *AIService {
	s := &AIService{
		getenv: getenv,
		connect: func(ctx context.Context, cfg config.Config) (llm.Model, error) {
			model, err := connect(ctx, cfg)
			if err != nil {
				return nil, apiKey(cfg.APIKey).hideInError(err)
			}
			return apiKeyHidingModel{model: model, apiKey: apiKey(cfg.APIKey)}, nil
		},
		menu:     menu,
		progress: progress,
		writing:  make(chan struct{}, 1),
	}
	s.showMenu()

	return s
}

func (s *AIService) Settings() string {
	read, err := s.readSettings()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	b, _ := json.Marshal(settings{
		Provider:          setting(read.Provider),
		Endpoint:          setting(read.Endpoint),
		Model:             setting(read.Model),
		CheapModel:        setting(read.CheapModel),
		Effort:            setting(read.Effort),
		CredentialCommand: setting(read.CredentialCommand),
	})

	return string(b)
}

func (s *AIService) SaveSettings(request string) string {
	s.writing <- struct{}{}
	defer func() { <-s.writing }()

	values, err := s.fieldValuesIn(request)
	if err != nil {
		return pipeline.ErrorJSON("reading the settings to save: " + err.Error())
	}
	saved := values.settingsWith(s.getenv)

	path, err := config.Path()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	keys, err := s.keyStore()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	if _, err := config.ResolveSettings(saved, s.getenv, keys, config.CredentialProviders(saved.CredentialCommand.Value)...); err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	if err := config.WriteSettings(path, saved); err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	keyErr := config.SaveAPIKey(saved, s.getenv, keys)
	s.showMenu()
	if keyErr != nil {
		return pipeline.ErrorJSON(keyErr.Error())
	}

	return s.Settings()
}

func (s *AIService) Status() string {
	current, err := s.currentStatus()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	b, _ := json.Marshal(current)

	return string(b)
}

func (s *AIService) CheckSettings(ctx context.Context, request string) string {
	values, err := s.fieldValuesIn(request)
	if err != nil {
		return pipeline.ErrorJSON("reading the settings to check: " + err.Error())
	}

	keys, err := s.keyStore()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	cfg, err := config.ResolveSettings(values.settingsWith(s.getenv), s.getenv, keys, config.CredentialProviders(values.settingsWith(s.getenv).CredentialCommand.Value)...)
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

func (s *AIService) Edit(ctx context.Context, request string) string {
	sent, err := s.editRequestIn(request)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	cfg, err := s.configForCall()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	ctx, cancel := context.WithTimeout(ctx, editTimeout)
	defer cancel()

	model, err := s.connect(ctx, cfg)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	proposed, err := edit.Propose(ctx, model, cfg.Effort, edit.Request{
		Instruction:  sent.Instruction,
		Source:       sent.Source,
		Filename:     sent.Filename,
		Focus:        sent.Focus.selected(),
		ConvertToDCB: sent.convertedContext(),
	}, edit.WithProgress(func(attempt edit.Attempt) {
		s.reportAttempt(sent.CallNumber, attempt.Number, attempt.MaxAttempts, attempt.Added)
	}))
	spent := usage{InputTokens: proposed.Usage.InputTokens, OutputTokens: proposed.Usage.OutputTokens}
	if err != nil {
		return s.failedCallAnswer(ctx, err, editTimeout, spent)
	}

	b, _ := json.Marshal(proposal{
		Source:    proposed.Source,
		Diff:      proposed.Diff,
		Changes:   s.changesOf(proposed.Changes),
		Added:     diagnostic.Records(proposed.Added),
		Removed:   diagnostic.Records(proposed.Removed),
		Converged: proposed.Converged,
		Attempts:  proposed.Attempts,
		Notes:     proposed.Notes,
		Usage:     spent,
	})

	return string(b)
}

func (s *AIService) Ask(ctx context.Context, request string) string {
	sent, err := s.askRequestIn(request)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	cfg, err := s.configForCall()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()

	model, err := s.connect(ctx, cfg)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	answered, err := ask.Question(ctx, model, cfg.Effort, ask.Request{
		Question: sent.Question,
		Source:   sent.Source,
		Filename: sent.Filename,
	})
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return pipeline.ErrorJSON(fmt.Sprintf("the provider did not answer in %s", askTimeout))
		}
		return pipeline.ErrorJSON(err.Error())
	}

	b, _ := json.Marshal(answer{
		Parts: s.answerPartsOf(answered.Parts),
		Usage: usage{InputTokens: answered.Usage.InputTokens, OutputTokens: answered.Usage.OutputTokens},
	})

	return string(b)
}

func (s *AIService) Review(ctx context.Context, request string) string {
	sent, err := s.reviewRequestIn(request)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	cfg, err := s.configForCall()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()

	model, err := s.connect(ctx, cfg)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	reviewed, err := review.Review(ctx, model, sent.Source, sent.Filename)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return pipeline.ErrorJSON(fmt.Sprintf("the provider did not answer in %s", reviewTimeout))
		}
		return pipeline.ErrorJSON(err.Error())
	}

	parsed, _ := oracle.Parse(sent.Source, sent.Filename)
	b, _ := json.Marshal(reviewReport{
		Findings:       s.findingsOf(reviewed.Findings, parsed),
		Threshold:      reviewed.Threshold,
		BelowThreshold: reviewed.BelowThreshold,
		Usage:          usage{InputTokens: reviewed.Usage.InputTokens, OutputTokens: reviewed.Usage.OutputTokens},
	})

	return string(b)
}

func (s *AIService) MoveFindings(request string) string {
	sent, err := s.moveRequestIn(request)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	parsed, diagnostics := oracle.Parse(sent.Source, sent.Filename)
	if len(diagnostics) > 0 {
		return pipeline.ErrorJSON((&review.ParseError{Diagnostics: diagnostics}).Error())
	}

	b, _ := json.Marshal(movedFindings{Findings: sent.movedIn(parsed)})

	return string(b)
}

func (s *AIService) GenerateQuestions(ctx context.Context, request string) string {
	sent, err := s.questionsRequestIn(request)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	cfg, err := s.configForCall()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	ctx, cancel := context.WithTimeout(ctx, questionsTimeout)
	defer cancel()

	model, err := s.connect(ctx, cfg)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	asked, err := generate.Questions(ctx, model, sent.Description)
	spent := usage{InputTokens: asked.Usage.InputTokens, OutputTokens: asked.Usage.OutputTokens}
	if err != nil {
		return s.failedCallAnswer(ctx, err, questionsTimeout, spent)
	}

	b, _ := json.Marshal(questionnaire{Questions: s.questionsOf(asked.Questions), Usage: spent})

	return string(b)
}

func (s *AIService) GenerateDraft(ctx context.Context, request string) string {
	sent, err := s.draftRequestIn(request)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	cfg, err := s.configForCall()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	ctx, cancel := context.WithTimeout(ctx, draftTimeout)
	defer cancel()

	model, err := s.connect(ctx, cfg)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	drafted, err := generate.DraftModel(ctx, model, sent.generatorRequest(), generate.WithProgress(func(attempt generate.Attempt) {
		s.reportAttempt(sent.CallNumber, attempt.Number, attempt.MaxAttempts, attempt.Diagnostics)
	}))
	spent := usage{InputTokens: drafted.Usage.InputTokens, OutputTokens: drafted.Usage.OutputTokens}
	if err != nil {
		return s.failedCallAnswer(ctx, err, draftTimeout, spent)
	}

	source := drafted.Source
	if drafted.Converged {
		source = s.arrangedDraft(drafted.Source)
	}

	b, _ := json.Marshal(draft{
		Source:      source,
		SVG:         s.svgOf(source),
		Converged:   drafted.Converged,
		Attempts:    drafted.Attempts,
		Assumptions: append([]string{}, drafted.Assumptions...),
		Rules:       s.rulesOf(drafted.Rules),
		Diagnostics: diagnostic.Records(drafted.Diagnostics),
		Usage:       spent,
	})

	return string(b)
}

func (s *AIService) APIKeySource(request string) string {
	values, err := s.fieldValuesIn(request)
	if err != nil {
		return pipeline.ErrorJSON("reading the settings to find the API key: " + err.Error())
	}

	keys, err := s.keyStore()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	return s.keySourceOf(values.settingsWith(s.getenv), keys)
}

func (s *AIService) ClearAPIKey(request string) string {
	s.writing <- struct{}{}
	defer func() { <-s.writing }()

	values, err := s.fieldValuesIn(request)
	if err != nil {
		return pipeline.ErrorJSON("reading the settings to clear the API key: " + err.Error())
	}
	cleared := values.settingsWith(s.getenv)

	keys, err := s.keyStore()
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	if err := config.ClearAPIKey(cleared, keys); err != nil {
		return pipeline.ErrorJSON(err.Error())
	}
	s.showMenu()

	return s.keySourceOf(cleared, keys)
}

func (s *AIService) SetUndoAvailable(available bool) {
	if s.menu == nil {
		return
	}
	s.menu.SetUndoAvailable(available)
}

func (s *AIService) fieldValuesIn(request string) (fieldValues, error) {
	var values fieldValues
	decoder := json.NewDecoder(strings.NewReader(request))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&values)

	return values, err
}

func (s *AIService) editRequestIn(request string) (editRequest, error) {
	var sent editRequest
	decoder := json.NewDecoder(strings.NewReader(request))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&sent); err != nil {
		return editRequest{}, fmt.Errorf("reading the edit request: %w", err)
	}
	if strings.TrimSpace(sent.Instruction) == "" {
		return editRequest{}, errors.New("the instruction is empty: write what to change in the model")
	}
	if strings.TrimSpace(sent.Source) == "" {
		return editRequest{}, errors.New("the model source is empty: there is no model to change")
	}
	if sent.Focus != nil && (strings.TrimSpace(sent.Focus.Kind) == "" || strings.TrimSpace(sent.Focus.Name) == "") {
		return editRequest{}, errors.New("the focus needs a kind and a name: send the type and the label of the selected node")
	}
	if sent.ConvertToDCB && (sent.Focus == nil || sent.Focus.Kind != "context") {
		return editRequest{}, errors.New("a conversion to DCB needs the context as the focus: send the kind context and the name of the context to convert")
	}

	return sent, nil
}

func (s *AIService) askRequestIn(request string) (askRequest, error) {
	var sent askRequest
	decoder := json.NewDecoder(strings.NewReader(request))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&sent); err != nil {
		return askRequest{}, fmt.Errorf("reading the question: %w", err)
	}
	if strings.TrimSpace(sent.Question) == "" {
		return askRequest{}, errors.New("the question is empty: write what to ask about the model")
	}
	if strings.TrimSpace(sent.Source) == "" {
		return askRequest{}, errors.New("the model source is empty: there is no model to ask about")
	}

	return sent, nil
}

func (s *AIService) reviewRequestIn(request string) (reviewRequest, error) {
	var sent reviewRequest
	decoder := json.NewDecoder(strings.NewReader(request))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&sent); err != nil {
		return reviewRequest{}, fmt.Errorf("reading the review request: %w", err)
	}
	if strings.TrimSpace(sent.Source) == "" {
		return reviewRequest{}, errors.New("the model source is empty: there is no model to review")
	}
	sent.Filename = pipeline.ReportedFilename(sent.Filename)

	return sent, nil
}

func (s *AIService) moveRequestIn(request string) (moveRequest, error) {
	var sent moveRequest
	decoder := json.NewDecoder(strings.NewReader(request))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&sent); err != nil {
		return moveRequest{}, fmt.Errorf("reading the move request: %w", err)
	}
	if strings.TrimSpace(sent.Source) == "" {
		return moveRequest{}, errors.New("the model source is empty: there is no model to move the findings in")
	}
	sent.Filename = pipeline.ReportedFilename(sent.Filename)

	return sent, nil
}

func (s *AIService) questionsRequestIn(request string) (questionsRequest, error) {
	var sent questionsRequest
	decoder := json.NewDecoder(strings.NewReader(request))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&sent); err != nil {
		return questionsRequest{}, fmt.Errorf("reading the description: %w", err)
	}
	if strings.TrimSpace(sent.Description) == "" {
		return questionsRequest{}, errors.New("the description is empty: write what happens in the domain of the model")
	}

	return sent, nil
}

func (s *AIService) draftRequestIn(request string) (draftRequest, error) {
	var sent draftRequest
	decoder := json.NewDecoder(strings.NewReader(request))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&sent); err != nil {
		return draftRequest{}, fmt.Errorf("reading the draft request: %w", err)
	}
	if strings.TrimSpace(sent.Description) == "" {
		return draftRequest{}, errors.New("the description is empty: write what happens in the domain of the model")
	}

	return sent, nil
}

func (s *AIService) changesOf(proposed []edit.Change) []change {
	changes := make([]change, 0, len(proposed))
	for _, c := range proposed {
		changes = append(changes, change{Action: c.Action, Kind: c.Kind, Name: c.Name, InFocus: c.InFocus})
	}

	return changes
}

func (s *AIService) answerPartsOf(parts []ask.Part) []answerPart {
	answered := make([]answerPart, 0, len(parts))
	for _, p := range parts {
		answered = append(answered, answerPart{Text: p.Text, Kind: string(p.Element.Kind), Name: p.Element.Name, InModel: p.InModel})
	}

	return answered
}

func (s *AIService) findingsOf(reviewed []review.Finding, model *ast.Model) []finding {
	findings := make([]finding, 0, len(reviewed))
	for _, f := range reviewed {
		nodePosition, _ := f.Element.NodePositionIn(model)
		findings = append(findings, finding{
			File:       f.Filename,
			Line:       f.Line,
			Column:     f.Column,
			Severity:   f.Severity.String(),
			Message:    f.Message,
			RuleName:   f.RuleName,
			Confidence: f.Confidence,
			Direction:  f.Direction,
			Evidence:   f.Evidence,
			Element:    findingElement{Kind: f.Element.Kind, Name: f.Element.Name, Scope: f.Element.Scope},
			NodeLine:   nodePosition.Line,
			NodeColumn: nodePosition.Column,
		})
	}

	return findings
}

func (s *AIService) questionsOf(asked []generate.Question) []question {
	questions := make([]question, 0, len(asked))
	for _, q := range asked {
		choices := make([]choice, 0, len(q.Choices))
		for _, c := range q.Choices {
			choices = append(choices, choice{Letter: c.Letter, Text: c.Text})
		}
		questions = append(questions, question{Number: q.Number, Topic: q.Topic, Text: q.Text, Choices: choices})
	}

	return questions
}

func (s *AIService) arrangedDraft(source string) string {
	drafted, _ := oracle.Parse(source, "")
	arrange.Model(drafted)

	return formatter.Format(drafted)
}

func (s *AIService) svgOf(source string) string {
	if strings.TrimSpace(source) == "" {
		return ""
	}
	drafted, diagnostics := oracle.Parse(source, "")
	if len(diagnostics) > 0 {
		return ""
	}
	drawn, err := diagram.ExportSVG(drafted, diagram.StyleAuto)
	if err != nil {
		return ""
	}

	return string(drawn)
}

func (s *AIService) rulesOf(drafted []generate.Rule) []rule {
	rules := make([]rule, 0, len(drafted))
	for _, r := range drafted {
		rules = append(rules, rule{Slice: r.Slice, Text: r.Text})
	}

	return rules
}

func (s *AIService) failedCallAnswer(ctx context.Context, err error, timeout time.Duration, spent usage) string {
	message := err.Error()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		message = fmt.Sprintf("the provider did not answer in %s", timeout)
	}
	b, _ := json.Marshal(failedCall{Error: message, Usage: spent})

	return string(b)
}

func (s *AIService) reportAttempt(callNumber int, attempt int, maxAttempts int, added []*diagnostic.Entry) {
	if s.progress == nil {
		return
	}

	b, _ := json.Marshal(attemptReport{
		CallNumber:  callNumber,
		Attempt:     attempt,
		MaxAttempts: maxAttempts,
		Added:       diagnostic.Records(added),
	})
	s.progress.AttemptEnded(string(b))
}

func (s *AIService) configForCall() (config.Config, error) {
	read, err := s.readSettings()
	if err != nil {
		return config.Config{}, err
	}
	keys, err := s.keyStore()
	if err != nil {
		return config.Config{}, err
	}
	cfg, err := config.ResolveSettings(read, s.getenv, keys, config.CredentialProviders(read.CredentialCommand.Value)...)
	if err != nil {
		return config.Config{}, err
	}
	if err := config.RequireAPIKey(cfg, keys); err != nil {
		return config.Config{}, err
	}

	return cfg, nil
}

func (s *AIService) keySourceOf(settings config.Settings, keys config.KeyStore) string {
	cmdSetting := s.readCredentialCommand()
	if cmdSetting != "" {
		settings.CredentialCommand = config.Setting{Value: cmdSetting}
	}
	source, host, err := config.APIKeySource(settings, s.getenv, keys, config.CredentialProviders(settings.CredentialCommand.Value)...)
	if err != nil {
		return pipeline.ErrorJSON(err.Error())
	}

	b, _ := json.Marshal(keySource{Source: source, Variable: config.APIKeyVariable(settings, s.getenv), Host: host})

	return string(b)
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

func (s *AIService) readCredentialCommand() string {
	settings, err := s.readSettings()
	if err != nil {
		return ""
	}
	return settings.CredentialCommand.Value
}

func (s *AIService) currentStatus() (status, error) {
	read, err := s.readSettings()
	if err != nil {
		return status{}, err
	}

	keys, err := s.keyStore()
	if err != nil {
		return status{}, err
	}
	cfg, err := config.ResolveSettings(read, s.getenv, keys, config.CredentialProviders(read.CredentialCommand.Value)...)
	configured := !errors.Is(err, config.ErrNotConfigured)
	if configured && err != nil {
		return status{}, err
	}
	sources, err := config.APIKeySources(s.getenv, keys, read.Endpoint.Value, config.CredentialProviders(read.CredentialCommand.Value)...)
	if err != nil {
		return status{}, err
	}
	if !configured {
		return status{APIKeySources: sources}, nil
	}

	return status{
		Configured:    true,
		Provider:      cfg.Provider,
		Model:         cfg.Model,
		Host:          cfg.Host(),
		TestedTier:    cfg.InTestedTier(),
		Notice:        cfg.TestedTierNotice(),
		APIKeySources: sources,
	}, nil
}

func (s *AIService) showMenu() {
	if s.menu == nil {
		return
	}
	current, err := s.currentStatus()
	s.menu.Show(err == nil && current.Configured)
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
	Provider          setting `json:"provider"`
	Endpoint          setting `json:"endpoint"`
	Model             setting `json:"model"`
	CheapModel        setting `json:"cheap_model"`
	Effort            setting `json:"effort"`
	CredentialCommand setting `json:"credential_command"`
}

type status struct {
	Configured    bool              `json:"configured"`
	Provider      string            `json:"provider"`
	Model         string            `json:"model"`
	Host          string            `json:"host"`
	TestedTier    bool              `json:"tested_tier"`
	Notice        string            `json:"notice"`
	APIKeySources map[string]string `json:"api_key_sources"`
}

type check struct {
	Text         string `json:"text"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
}

type focus struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

func (f *focus) selected() *edit.Focus {
	if f == nil {
		return nil
	}

	return &edit.Focus{Kind: f.Kind, Name: f.Name}
}

type editRequest struct {
	Instruction  string `json:"instruction"`
	Source       string `json:"source"`
	Filename     string `json:"filename"`
	Focus        *focus `json:"focus"`
	CallNumber   int    `json:"call_number"`
	ConvertToDCB bool   `json:"convert_to_dcb"`
}

func (r editRequest) convertedContext() string {
	if !r.ConvertToDCB {
		return ""
	}

	return r.Focus.Name
}

type change struct {
	Action  string `json:"action"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	InFocus bool   `json:"in_focus"`
}

type usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type proposal struct {
	Source    string              `json:"source"`
	Diff      string              `json:"diff"`
	Changes   []change            `json:"changes"`
	Added     []diagnostic.Record `json:"added"`
	Removed   []diagnostic.Record `json:"removed"`
	Converged bool                `json:"converged"`
	Attempts  int                 `json:"attempts"`
	Notes     string              `json:"notes"`
	Usage     usage               `json:"usage"`
}

type failedCall struct {
	Error string `json:"error"`
	Usage usage  `json:"usage"`
}

type askRequest struct {
	Question string `json:"question"`
	Source   string `json:"source"`
	Filename string `json:"filename"`
}

type answerPart struct {
	Text    string `json:"text"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	InModel bool   `json:"in_model"`
}

type answer struct {
	Parts []answerPart `json:"parts"`
	Usage usage        `json:"usage"`
}

type reviewRequest struct {
	Source   string `json:"source"`
	Filename string `json:"filename"`
}

type findingElement struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

type finding struct {
	File       string         `json:"file"`
	Line       int            `json:"line"`
	Column     int            `json:"column"`
	Severity   string         `json:"severity"`
	Message    string         `json:"message"`
	RuleName   string         `json:"rule_name"`
	Confidence float64        `json:"confidence"`
	Direction  string         `json:"direction"`
	Evidence   string         `json:"evidence"`
	Element    findingElement `json:"element"`
	NodeLine   int            `json:"node_line"`
	NodeColumn int            `json:"node_column"`
}

type reviewReport struct {
	Findings       []finding `json:"findings"`
	Threshold      float64   `json:"threshold"`
	BelowThreshold int       `json:"below_threshold"`
	Usage          usage     `json:"usage"`
}

type moveRequest struct {
	Source   string    `json:"source"`
	Filename string    `json:"filename"`
	Findings []finding `json:"findings"`
}

func (r moveRequest) movedIn(model *ast.Model) []finding {
	moved := make([]finding, 0, len(r.Findings))
	for _, f := range r.Findings {
		element := review.Element(f.Element)
		position, ok := element.PositionIn(model)
		if !ok {
			continue
		}
		nodePosition, _ := element.NodePositionIn(model)
		f.File = r.Filename
		f.Line = position.Line
		f.Column = position.Column
		f.NodeLine = nodePosition.Line
		f.NodeColumn = nodePosition.Column
		moved = append(moved, f)
	}
	slices.SortStableFunc(moved, func(a, b finding) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})

	return moved
}

type movedFindings struct {
	Findings []finding `json:"findings"`
}

type questionsRequest struct {
	Description string `json:"description"`
}

type choice struct {
	Letter string `json:"letter"`
	Text   string `json:"text"`
}

type question struct {
	Number  int      `json:"number"`
	Topic   string   `json:"topic"`
	Text    string   `json:"text"`
	Choices []choice `json:"choices"`
}

type questionnaire struct {
	Questions []question `json:"questions"`
	Usage     usage      `json:"usage"`
}

type questionAnswer struct {
	Number int    `json:"number"`
	Letter string `json:"letter"`
	Text   string `json:"text"`
}

type draftRequest struct {
	Description string           `json:"description"`
	Questions   []question       `json:"questions"`
	Answers     []questionAnswer `json:"answers"`
	CallNumber  int              `json:"call_number"`
}

func (r draftRequest) generatorRequest() generate.DraftRequest {
	questions := make([]generate.Question, 0, len(r.Questions))
	for _, q := range r.Questions {
		choices := make([]generate.Choice, 0, len(q.Choices))
		for _, c := range q.Choices {
			choices = append(choices, generate.Choice{Letter: c.Letter, Text: c.Text})
		}
		questions = append(questions, generate.Question{Number: q.Number, Topic: q.Topic, Text: q.Text, Choices: choices})
	}
	answers := make([]generate.Answer, 0, len(r.Answers))
	for _, a := range r.Answers {
		answers = append(answers, generate.Answer{Number: a.Number, Letter: a.Letter, Text: a.Text})
	}

	return generate.DraftRequest{Description: r.Description, Questions: questions, Answers: answers}
}

type rule struct {
	Slice string `json:"slice"`
	Text  string `json:"text"`
}

type draft struct {
	Source      string              `json:"source"`
	SVG         string              `json:"svg"`
	Converged   bool                `json:"converged"`
	Attempts    int                 `json:"attempts"`
	Assumptions []string            `json:"assumptions"`
	Rules       []rule              `json:"rules"`
	Diagnostics []diagnostic.Record `json:"diagnostics"`
	Usage       usage               `json:"usage"`
}

type attemptReport struct {
	CallNumber  int                 `json:"call_number"`
	Attempt     int                 `json:"attempt"`
	MaxAttempts int                 `json:"max_attempts"`
	Added       []diagnostic.Record `json:"added"`
}

type keySource struct {
	Source   string `json:"source"`
	Variable string `json:"variable"`
	Host     string `json:"host"`
}

type fieldValue struct {
	Value string `json:"value"`
}

type fieldValues struct {
	Provider          fieldValue `json:"provider"`
	Endpoint          fieldValue `json:"endpoint"`
	Model             fieldValue `json:"model"`
	CheapModel        fieldValue `json:"cheap_model"`
	Effort            fieldValue `json:"effort"`
	APIKey            fieldValue `json:"api_key"`
	CredentialCommand fieldValue `json:"credential_command"`
}

func (v fieldValues) settingsWith(getenv func(string) string) config.Settings {
	return config.Settings{
		Provider:          config.Setting{Value: v.Provider.Value},
		Endpoint:          config.Setting{Value: v.Endpoint.Value},
		Model:             config.Setting{Value: v.Model.Value},
		CheapModel:        config.Setting{Value: v.CheapModel.Value},
		Effort:            config.Setting{Value: v.Effort.Value},
		TypedKey:          strings.TrimSpace(v.APIKey.Value),
		CredentialCommand: config.Setting{Value: strings.TrimSpace(v.CredentialCommand.Value)},
	}.WithVariables(getenv)
}
