package config

const typedKeySource = "the typed key"

var _ CredentialProvider = TypedKeyProvider{}

type TypedKeyProvider struct {
	Value string
}

func (p TypedKeyProvider) Key(_, host string) (string, string, error) {
	if p.Value == "" {
		return "", "", nil
	}
	if host == "" {
		return "", "", errNoHost
	}
	return p.Value, typedKeySource, nil
}