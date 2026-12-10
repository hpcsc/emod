package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/zalando/go-keyring"
)

const (
	keyKeyStore = "EMOD_AI_KEY_STORE"

	keyStoreFileOnly  = "file"
	keyStoreService   = "emod"
	osCredentialStore = "the OS credential store"
)

type KeyStore struct {
	path     string
	fileOnly bool
}

func NewKeyStore(getenv func(string) string, path string) (KeyStore, error) {
	mode := getenv(keyKeyStore)
	if mode != "" && mode != keyStoreFileOnly {
		return KeyStore{}, fmt.Errorf("%s has an invalid value %q: the accepted value is %s", keyKeyStore, mode, keyStoreFileOnly)
	}
	return KeyStore{path: path, fileOnly: mode == keyStoreFileOnly}, nil
}

func (s KeyStore) Key(provider, host string) (key, source string, err error) {
	if host == "" {
		return "", "", nil
	}

	name := s.name(provider, host)
	if !s.fileOnly {
		if key, err := keyring.Get(keyStoreService, name); err == nil && key != "" {
			return key, osCredentialStore, nil
		}
	}

	fileKeys, err := s.readFile()
	if err != nil {
		return "", "", err
	}
	if key := fileKeys[name]; key != "" {
		return key, s.path, nil
	}
	return "", "", nil
}

func (s KeyStore) name(provider, host string) string {
	return provider + "/" + host
}

func (s KeyStore) places() string {
	if s.fileOnly {
		return "in " + s.path
	}
	return "in the OS credential store or in " + s.path
}

func (s KeyStore) readFile() (map[string]string, error) {
	content, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading credentials file %s: %w", s.path, err)
	}

	var fileKeys map[string]string
	if err := json.Unmarshal(content, &fileKeys); err != nil {
		return nil, fmt.Errorf("credentials file %s could not be parsed: it must be a JSON object from each <provider>/<host> name to its API key", s.path)
	}
	return fileKeys, nil
}
