package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func WriteSettings(path string, settings Settings) error {
	target, err := resolveLinks(path)
	if err != nil {
		return fmt.Errorf("config file %s: %w", path, err)
	}
	content, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("reading config file %s: %w", path, err)
	}
	if _, err := parseFile(path, content); err != nil {
		return err
	}

	var keys []string
	values := map[string]string{}
	for _, field := range []struct {
		key     string
		setting Setting
	}{
		{keyProvider, settings.Provider},
		{keyEndpoint, settings.Endpoint},
		{keyModel, settings.Model},
		{keyCheapModel, settings.CheapModel},
		{keyEffort, settings.Effort},
		{keyCredentialCommand, settings.CredentialCommand},
	} {
		if field.setting.Variable != "" {
			continue
		}
		if err := checkWritable(field.key, field.setting.Value); err != nil {
			return err
		}
		keys = append(keys, field.key)
		values[field.key] = field.setting.Value
	}

	if err := replaceFile(target, withValues(string(content), keys, values)); err != nil {
		return fmt.Errorf("writing config file %s: %w", path, err)
	}
	return nil
}

func resolveLinks(path string) (string, error) {
	target := path
	for range 40 {
		link, err := os.Readlink(target)
		if err != nil {
			return target, nil
		}
		if !filepath.IsAbs(link) {
			folder, err := filepath.EvalSymlinks(filepath.Dir(target))
			if err != nil {
				return "", err
			}
			link = filepath.Join(folder, link)
		}
		target = link
	}
	return "", errors.New("too many levels of symbolic links")
}

func replaceFile(target, content string) error {
	existing, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil {
		existing.Close()
	}

	folder := filepath.Dir(target)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	working, err := os.CreateTemp(folder, "."+filepath.Base(target)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(working.Name())

	_, err = working.WriteString(content)
	if err := errors.Join(err, working.Close()); err != nil {
		return err
	}
	return os.Rename(working.Name(), target)
}

func checkWritable(key, value string) error {
	reason := ""
	switch {
	case strings.ContainsAny(value, "\r\n"):
		reason = "with a line break"
	case strings.TrimSpace(value) != value:
		reason = "with spaces around it"
	case withoutQuotes(value) != value:
		reason = "with a pair of quotes around it"
	default:
		return nil
	}
	return fmt.Errorf("%s has an invalid value %q: the config file cannot hold a value %s", key, value, reason)
}

func withValues(content string, keys []string, values map[string]string) string {
	lines := strings.SplitAfter(content, "\n")
	lineKeys := make([]string, len(lines))
	lastLine := map[string]int{}
	for i, line := range lines {
		lineKeys[i], _, _ = parseLine(line)
		lastLine[lineKeys[i]] = i
	}

	var out strings.Builder
	for i, line := range lines {
		value, written := values[lineKeys[i]]
		switch {
		case !written:
			out.WriteString(line)
		case value != "" && lastLine[lineKeys[i]] == i:
			out.WriteString(lineKeys[i] + "=" + value + line[len(strings.TrimRight(line, "\r\n")):])
		}
	}
	for _, key := range keys {
		if _, held := lastLine[key]; held || values[key] == "" {
			continue
		}
		if out.Len() > 0 && !strings.HasSuffix(out.String(), "\n") {
			out.WriteString("\n")
		}
		out.WriteString(key + "=" + values[key] + "\n")
	}
	return out.String()
}
