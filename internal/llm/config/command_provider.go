package config

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const credentialCommandSource = "the credential command"

var _ CredentialProvider = CommandProvider{}

type CommandProvider struct {
	command string
}

func NewCommandProvider(command string) CommandProvider {
	return CommandProvider{command: command}
}

func (p CommandProvider) Key(_, _ string) (string, string, error) {
	return runCredentialCommand(p.command)
}

func CredentialProviders(credentialCommand string) []CredentialProvider {
	if credentialCommand == "" {
		return nil
	}
	return []CredentialProvider{NewCommandProvider(credentialCommand)}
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