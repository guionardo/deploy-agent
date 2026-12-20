// Package environment resolves manifest references into a process environment.
package environment

import (
	"errors"
	"fmt"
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
	result := make(map[string]string, len(manifest.Environment))
	for name, reference := range manifest.Environment {
		kind, source, _ := strings.Cut(reference, ":")
		value, err := resolve(kind, source, values, setupPath, inherited)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", name, err)
		}
		result[name] = value
	}
	return result, nil
}

func resolve(kind, source string, values map[string]string, setupPath string, inherited map[string]string) (string, error) {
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
