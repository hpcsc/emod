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

var errNoHost = errors.New("an API key needs an endpoint with a host, because the key store keeps each key under the name <provider>/<host>: write the endpoint as a URL, such as http://localhost:11434/v1")

var _ CredentialProvider = KeyStore{}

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

func (s KeyStore) Save(provider, host, key string) error {
	if host == "" {
		return errNoHost
	}
	if key == "" {
		return errors.New("an empty API key cannot be saved")
	}
	fileKeys, err := s.readFile()
	if err != nil {
		return err
	}

	name := s.name(provider, host)
	if !s.fileOnly && keyring.Set(keyStoreService, name, key) == nil {
		return s.removeFromFile(fileKeys, name)
	}

	if fileKeys == nil {
		fileKeys = map[string]string{}
	}
	fileKeys[name] = key
	return s.writeFile(fileKeys)
}

func (s KeyStore) Clear(provider, host string) error {
	fileKeys, err := s.readFile()
	if err != nil {
		return err
	}

	name := s.name(provider, host)
	if !s.fileOnly {
		_ = keyring.Delete(keyStoreService, name)
	}
	return s.removeFromFile(fileKeys, name)
}

func (s KeyStore) moveIntoOSCredentialStore(provider, host string) error {
	if s.fileOnly || host == "" {
		return nil
	}

	fileKeys, err := s.readFile()
	if err != nil {
		return err
	}
	name := s.name(provider, host)
	key := fileKeys[name]
	if key == "" || keyring.Set(keyStoreService, name, key) != nil {
		return nil
	}

	return s.removeFromFile(fileKeys, name)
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

func (s KeyStore) removeFromFile(fileKeys map[string]string, name string) error {
	if _, held := fileKeys[name]; !held {
		return nil
	}
	delete(fileKeys, name)
	return s.writeFile(fileKeys)
}

func (s KeyStore) writeFile(fileKeys map[string]string) error {
	content, _ := json.MarshalIndent(fileKeys, "", "  ")
	target, err := resolveLinks(s.path)
	if err == nil {
		err = replaceFile(target, string(content)+"\n")
	}
	if err != nil {
		return fmt.Errorf("writing credentials file %s: %w", s.path, err)
	}
	return nil
}
