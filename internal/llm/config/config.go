package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hpcsc/emod/internal/llm"
)

const (
	keyProvider           = "EMOD_AI_PROVIDER"
	keyAPIKey             = "EMOD_AI_API_KEY"
	keyModel              = "EMOD_AI_MODEL"
	keyCheapModel         = "EMOD_AI_MODEL_CHEAP"
	keyEffort             = "EMOD_AI_EFFORT"
	keyEndpoint           = "EMOD_AI_ENDPOINT"
	keyCredentialCommand  = "EMOD_AI_CREDENTIAL_COMMAND"

	ProviderAnthropic = "anthropic"
	ProviderOpenAI    = "openai"

	defaultProvider            = ProviderAnthropic
	defaultAnthropicModel      = "claude-opus-4-8"
	defaultAnthropicCheapModel = "claude-haiku-4-5"
	defaultEffort              = llm.EffortMedium

	testedTierNotice = `Notice: emod tests its AI features on Claude through the anthropic provider. With this provider,
emod checks the structure of each answer, but it does not measure the quality of the judgement.`

	typedKeySource           = "the typed key"
	credentialCommandSource  = "the credential command"
)

var apiKeyVariables = map[string]string{
	ProviderAnthropic: "ANTHROPIC_API_KEY",
	ProviderOpenAI:    "OPENAI_API_KEY",
}

var providerAPIs = map[string]string{
	ProviderAnthropic: "the Anthropic API",
	ProviderOpenAI:    "the OpenAI API",
}

var providerHosts = map[string]string{
	ProviderAnthropic: "api.anthropic.com",
	ProviderOpenAI:    "api.openai.com",
}

var ErrNotConfigured = errors.New("AI is not configured")

type CredentialProvider interface {
	Key(provider, host string) (key, source string, err error)
}

type CommandProvider struct {
	command string
}

func NewCommandProvider(command string) CommandProvider {
	return CommandProvider{command: command}
}

func (p CommandProvider) Key(_, _ string) (string, string, error) {
	return runCredentialCommand(p.command)
}

type Config struct {
	Provider     string
	Model        string
	CheapModel   string
	Effort       llm.Effort
	Endpoint     string
	APIKey       string
	APIKeySource string
}

func (c Config) ProviderAPI() string {
	return providerAPIs[c.Provider]
}

func (c Config) Host() string {
	if c.Endpoint == "" {
		return c.ProviderAPI()
	}

	endpoint, err := url.Parse(c.Endpoint)
	if err != nil {
		return ""
	}

	return endpoint.Host
}

func (c Config) InTestedTier() bool {
	return c.Provider == ProviderAnthropic
}

func (c Config) TestedTierNotice() string {
	if c.InTestedTier() {
		return ""
	}
	return testedTierNotice
}

type Setting struct {
	Value    string
	Variable string
	Default  string
	Defaults map[string]string
}

type Settings struct {
	Provider          Setting
	Endpoint          Setting
	Model             Setting
	CheapModel        Setting
	Effort            Setting
	TypedKey          string
	CredentialCommand Setting
}

func (s Settings) WithVariables(getenv func(string) string) Settings {
	values := map[string]string{
		keyProvider:   s.Provider.Value,
		keyEndpoint:   s.Endpoint.Value,
		keyModel:      s.Model.Value,
		keyCheapModel: s.CheapModel.Value,
		keyEffort:     s.Effort.Value,
	}
	read := func(key string) Setting {
		return readSetting(getenv, values, key)
	}

	return Settings{
		Provider:          read(keyProvider),
		Endpoint:          read(keyEndpoint),
		Model:             read(keyModel),
		CheapModel:        read(keyCheapModel),
		Effort:            read(keyEffort),
		TypedKey:          s.TypedKey,
		CredentialCommand: s.CredentialCommand,
	}
}

func (s Settings) provider() string {
	if s.Provider.Value == "" {
		return defaultProvider
	}
	return s.Provider.Value
}

// Flags carries string overrides supplied on the command line. An empty string
// means the flag was not provided and the next source in precedence is used.
type Flags struct {
	Provider   string
	Model      string
	CheapModel string
	Effort     string
	Endpoint   string
}

// Resolve merges sources in order default -> file -> env -> flags so the net
// precedence is flags > env > file > built-in default.
func Resolve(flags Flags, getenv func(string) string, filePath string, keys KeyStore) (Config, error) {
	fileValues, err := readFile(filePath)
	if err != nil {
		return Config{}, err
	}

	pick := func(flag, key string) Setting {
		if flag != "" {
			return Setting{Value: flag}
		}
		return readSetting(getenv, fileValues, key)
	}

	credentialSetting := readSetting(getenv, fileValues, keyCredentialCommand)
	var extraProviders []CredentialProvider
	if credentialSetting.Value != "" {
		extraProviders = append(extraProviders, NewCommandProvider(credentialSetting.Value))
	}

	cfg, err := ResolveSettings(Settings{
		Provider:          pick(flags.Provider, keyProvider),
		Endpoint:          pick(flags.Endpoint, keyEndpoint),
		Model:             pick(flags.Model, keyModel),
		CheapModel:        pick(flags.CheapModel, keyCheapModel),
		Effort:            pick(flags.Effort, keyEffort),
		CredentialCommand: credentialSetting,
	}, getenv, keys, extraProviders...)
	if err != nil {
		return Config{}, err
	}
	if err := RequireAPIKey(cfg, keys); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func ResolveSettings(settings Settings, getenv func(string) string, keys KeyStore, providers ...CredentialProvider) (Config, error) {
	provider := settings.Provider.Value
	model := settings.Model.Value
	cheapModel := settings.CheapModel.Value
	effortLevel := settings.Effort.Value
	endpoint := settings.Endpoint.Value
	emodAPIKey := getenv(keyAPIKey)
	settingSet := provider+model+cheapModel+effortLevel+endpoint+emodAPIKey != ""

	provider = settings.provider()
	if _, known := apiKeyVariables[provider]; !known {
		return Config{}, fmt.Errorf("%s has an invalid value %q: accepted providers are %s and %s", keyProvider, provider, ProviderAnthropic, ProviderOpenAI)
	}

	apiKey, apiKeySource := apiKeyOf(provider, getenv)
	if apiKey == "" || !settingSet {
		host := keyStoreHost(provider, endpoint)
		key, source, err := keys.Key(provider, host)
		if err != nil {
			return Config{}, err
		}
		for _, p := range providers {
			if apiKey == "" && key == "" {
				k, s, err := p.Key(provider, host)
				if err != nil {
					return Config{}, err
				}
				if k != "" {
					key, source = k, s
				}
			}
		}
		if apiKey == "" && settings.TypedKey != "" {
			if host == "" {
				return Config{}, errNoHost
			}
			key, source = settings.TypedKey, typedKeySource
		}
		if key == "" && !settingSet {
			return Config{}, ErrNotConfigured
		}
		if apiKey == "" {
			apiKey, apiKeySource = key, source
		}
	}

	effort, err := parseEffort(effortLevel)
	if err != nil {
		return Config{}, err
	}

	if model == "" {
		model = defaultModel(provider)
	}
	if model == "" {
		return Config{}, fmt.Errorf("%s is required for the %s provider: set it with the --ai-model flag, the %s environment variable, or the ~/.config/emod/config file", keyModel, provider, keyModel)
	}
	if cheapModel == "" {
		cheapModel = defaultCheapModel(provider, model)
	}

	return Config{
		Provider:     provider,
		Model:        model,
		CheapModel:   cheapModel,
		Effort:       effort,
		Endpoint:     endpoint,
		APIKey:       apiKey,
		APIKeySource: apiKeySource,
	}, nil
}

func RequireAPIKey(cfg Config, keys KeyStore) error {
	if cfg.APIKey != "" || cfg.Provider != ProviderAnthropic {
		return nil
	}

	required := fmt.Sprintf("an API key is required: set %s or %s in the environment", keyAPIKey, apiKeyVariables[cfg.Provider])
	host := keyStoreHost(cfg.Provider, cfg.Endpoint)
	if host == "" {
		return errors.New(required)
	}
	return fmt.Errorf("%s, or keep the key under the name %s %s, or set %s to a command that prints an API key", required, keys.name(cfg.Provider, host), keys.places(), keyCredentialCommand)
}

func APIKeySources(getenv func(string) string, keys KeyStore, endpoint string) (map[string]string, error) {
	sources := map[string]string{}
	for provider := range apiKeyVariables {
		source, err := apiKeySourceOf(provider, endpoint, getenv, keys)
		if err != nil {
			return nil, err
		}
		sources[provider] = source
	}

	return sources, nil
}

func APIKeySource(settings Settings, getenv func(string) string, keys KeyStore) (source, host string, err error) {
	provider := settings.provider()
	endpoint := settings.Endpoint.Value
	source, err = apiKeySourceOf(provider, endpoint, getenv, keys)
	if err != nil {
		return "", "", err
	}

	return source, Config{Provider: provider, Endpoint: endpoint}.Host(), nil
}

func APIKeyVariable(settings Settings, getenv func(string) string) string {
	_, variable := apiKeyOf(settings.provider(), getenv)
	return variable
}

func ClearAPIKey(settings Settings, keys KeyStore) error {
	provider := settings.provider()
	return keys.Clear(provider, keyStoreHost(provider, settings.Endpoint.Value))
}

func SaveAPIKey(settings Settings, getenv func(string) string, keys KeyStore) error {
	provider := settings.provider()
	if variableKey, _ := apiKeyOf(provider, getenv); variableKey != "" {
		return nil
	}

	host := keyStoreHost(provider, settings.Endpoint.Value)
	if settings.TypedKey == "" {
		return keys.moveIntoOSCredentialStore(provider, host)
	}

	return keys.Save(provider, host, settings.TypedKey)
}

func CredentialProviders(settings Settings) []CredentialProvider {
	if settings.CredentialCommand.Value == "" {
		return nil
	}
	return []CredentialProvider{NewCommandProvider(settings.CredentialCommand.Value)}
}

func ReadSettings(getenv func(string) string, filePath string) (Settings, error) {
	fileValues, err := readFile(filePath)
	if err != nil {
		return Settings{}, err
	}

	read := func(key string) Setting {
		return readSetting(getenv, fileValues, key)
	}

	settings := Settings{
		Provider:          read(keyProvider),
		Endpoint:          read(keyEndpoint),
		Model:             read(keyModel),
		CheapModel:        read(keyCheapModel),
		Effort:            read(keyEffort),
		CredentialCommand: read(keyCredentialCommand),
	}

	named := settings.provider()
	setDefaults := func(setting *Setting, defaultFor func(provider string) string) {
		setting.Default = defaultFor(named)
		setting.Defaults = map[string]string{}
		for provider := range apiKeyVariables {
			setting.Defaults[provider] = defaultFor(provider)
		}
	}
	setDefaults(&settings.Provider, func(string) string { return defaultProvider })
	setDefaults(&settings.Endpoint, func(string) string { return "" })
	setDefaults(&settings.Model, defaultModel)
	setDefaults(&settings.CheapModel, func(provider string) string { return defaultCheapModel(provider, settings.Model.Value) })
	setDefaults(&settings.Effort, func(string) string { return defaultEffort.String() })

	return settings, nil
}

func Path() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("determining home directory for ~/.config/emod/config: %w", err)
	}
	return filepath.Join(home, ".config", "emod", "config"), nil
}

func CredentialsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("determining home directory for ~/.config/emod/credentials.json: %w", err)
	}
	return filepath.Join(home, ".config", "emod", "credentials.json"), nil
}

func Load(flags Flags) (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	credentialsPath, err := CredentialsPath()
	if err != nil {
		return Config{}, err
	}
	keys, err := NewKeyStore(os.Getenv, credentialsPath)
	if err != nil {
		return Config{}, err
	}
	return Resolve(flags, os.Getenv, path, keys)
}

func readSetting(getenv func(string) string, fileValues map[string]string, key string) Setting {
	if v := getenv(key); v != "" {
		return Setting{Value: v, Variable: key}
	}
	return Setting{Value: fileValues[key]}
}

func apiKeyOf(provider string, getenv func(string) string) (apiKey, source string) {
	if value := getenv(keyAPIKey); value != "" {
		return value, keyAPIKey
	}
	variable := apiKeyVariables[provider]
	if value := getenv(variable); value != "" {
		return value, variable
	}

	return "", ""
}

func apiKeySourceOf(provider, endpoint string, getenv func(string) string, keys KeyStore) (string, error) {
	if _, variable := apiKeyOf(provider, getenv); variable != "" {
		return variable, nil
	}
	_, source, err := keys.Key(provider, keyStoreHost(provider, endpoint))

	return source, err
}

func keyStoreHost(provider, endpoint string) string {
	if endpoint == "" {
		return providerHosts[provider]
	}

	parsed, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}

	return strings.ToLower(parsed.Host)
}

func defaultModel(provider string) string {
	if provider == ProviderAnthropic {
		return defaultAnthropicModel
	}
	return ""
}

func defaultCheapModel(provider, model string) string {
	switch provider {
	case ProviderAnthropic:
		return defaultAnthropicCheapModel
	case ProviderOpenAI:
		return model
	}
	return ""
}

func parseEffort(value string) (llm.Effort, error) {
	switch value {
	case "":
		return defaultEffort, nil
	case "low":
		return llm.EffortLow, nil
	case "medium":
		return llm.EffortMedium, nil
	case "high":
		return llm.EffortHigh, nil
	case "xhigh":
		return llm.EffortXHigh, nil
	default:
		return llm.EffortUnset, fmt.Errorf("%s has an invalid value %q: accepted levels are low, medium, high, xhigh", keyEffort, value)
	}
}

func readFile(filePath string) (map[string]string, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("reading config file %s: %w", filePath, err)
	}
	return parseFile(filePath, content)
}

func parseFile(filePath string, content []byte) (map[string]string, error) {
	values := map[string]string{}
	for i, line := range strings.SplitAfter(string(content), "\n") {
		key, value, parsed := parseLine(line)
		if !parsed {
			return nil, fmt.Errorf("config file %s could not be parsed: line %d is missing a '=' separator", filePath, i+1)
		}
		if key != "" {
			values[key] = value
		}
	}
	if _, ok := values[keyAPIKey]; ok {
		return nil, fmt.Errorf("config file %s holds %s: remove the line, and set the key in the environment", filePath, keyAPIKey)
	}

	return values, nil
}

func parseLine(line string) (key, value string, parsed bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", true
	}
	key, value, parsed = strings.Cut(line, "=")
	if !parsed {
		return "", "", false
	}
	return strings.TrimSpace(key), withoutQuotes(strings.TrimSpace(value)), true
}

func withoutQuotes(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

func runCredentialCommand(command string) (string, string, error) {
	cmd := exec.Command("sh", "-c", command)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("the credential command failed: %w", err)
	}
	value := strings.TrimSpace(string(out))
	if value == "" {
		return "", "", errors.New("the credential command printed no API key")
	}
	return value, credentialCommandSource, nil
}
