// Package environment resolves manifest references into a process environment.
package environment

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/guionardo/deploy-agent/internal/setupstore"
)

// Resolve returns only the variables declared by the manifest. Inherited
// values must be requested explicitly with inherit:NAME.
func Resolve(manifestPath, setupPath string, inherited map[string]string) (map[string]string, error) {
	manifest, err := config.LoadManifest(manifestPath)
	if err != nil {
		return nil, err
	}
	values, err := setupstore.EnvList(setupPath)
	if err != nil {
		return nil, fmt.Errorf("load environment values: %w", err)
	}
	dotenv, err := loadDotenv(manifestPath, manifest.Dotenv)
	if err != nil {
		return nil, err
	}
	result := make(map[string]string, len(manifest.Environment))
	for name, reference := range manifest.Environment {
		kind, source, _ := strings.Cut(reference, ":")
		value, err := resolve(kind, source, values, dotenv, setupPath, inherited)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", name, err)
		}
		result[name] = value
	}
	return result, nil
}

// Apply builds the environment passed to a process. The base slice must be an
// explicit allowlist supplied by the supervisor; this function never reads the
// agent's ambient environment.
func Apply(base []string, resolved map[string]string) ([]string, error) {
	values := map[string]string{}
	order := make([]string, 0, len(base)+len(resolved))
	for _, entry := range base {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || !validEnvironmentName(name) || strings.ContainsRune(value, 0) {
			return nil, errors.New("invalid base process environment entry")
		}
		if _, exists := values[name]; !exists {
			order = append(order, name)
		}
		values[name] = value
	}
	newNames := make([]string, 0, len(resolved))
	for name, value := range resolved {
		if !validEnvironmentName(name) || strings.ContainsRune(value, 0) {
			return nil, errors.New("invalid resolved process environment entry")
		}
		if _, exists := values[name]; !exists {
			newNames = append(newNames, name)
		}
		values[name] = value
	}
	sort.Strings(newNames)
	order = append(order, newNames...)
	result := make([]string, 0, len(order))
	for _, name := range order {
		result = append(result, name+"="+values[name])
	}
	return result, nil
}

func resolve(kind, source string, values, dotenv map[string]string, setupPath string, inherited map[string]string) (string, error) {
	switch kind {
	case "env":
		value, ok := values[source]
		if !ok {
			return "", errors.New("environment value is not configured")
		}
		return value, nil
	case "secret":
		value, ok, err := setupstore.SecretGet(setupPath, source)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", errors.New("secret is not configured")
		}
		return value, nil
	case "dotenv":
		value, ok := dotenv[source]
		if !ok {
			return "", errors.New("dotenv value is not configured")
		}
		return value, nil
	case "inherit":
		value, ok := inherited[source]
		if !ok {
			return "", errors.New("inherited value is not available")
		}
		return value, nil
	default:
		return "", errors.New("unsupported environment reference")
	}
}

func loadDotenv(manifestPath string, files []string) (map[string]string, error) {
	values := map[string]string{}
	base := filepath.Dir(manifestPath)
	for _, name := range files {
		file, err := os.Open(filepath.Join(base, name))
		if err != nil {
			return nil, errors.New("open declared dotenv file")
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			name, value, ok := strings.Cut(line, "=")
			name = strings.TrimSpace(name)
			if !ok || !validEnvironmentName(name) {
				_ = file.Close()
				return nil, errors.New("invalid declared dotenv entry")
			}
			value = strings.TrimSpace(value)
			if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
				if value[0] == '"' {
					decoded, err := strconv.Unquote(value)
					if err != nil {
						_ = file.Close()
						return nil, errors.New("invalid declared dotenv value")
					}
					value = decoded
				} else {
					value = value[1 : len(value)-1]
				}
			}
			values[name] = value
		}
		if err := scanner.Err(); err != nil {
			_ = file.Close()
			return nil, errors.New("read declared dotenv file")
		}
		if err := file.Close(); err != nil {
			return nil, errors.New("close declared dotenv file")
		}
	}
	return values, nil
}

func validEnvironmentName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}
