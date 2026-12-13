package config

var _ CredentialProvider = EnvProvider{}

type EnvProvider struct {
	getenv func(string) string
}

func (p EnvProvider) Key(provider, _ string) (string, string, error) {
	if value := p.getenv(keyAPIKey); value != "" {
		return value, keyAPIKey, nil
	}
	variable := apiKeyVariables[provider]
	if value := p.getenv(variable); value != "" {
		return value, variable, nil
	}
	return "", "", nil
}