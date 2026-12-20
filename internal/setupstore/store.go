// Package setupstore owns setup-scoped environment and secret persistence.
package setupstore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
	gssecrets "github.com/guionardo/gs-secrets/pkg/secrets"
	"github.com/pelletier/go-toml/v2"
)

// Paths returns the private files owned by one setup.
func Paths(setupPath string) (envFile, secretFile string, err error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", "", err
	}
	abs, err := filepath.Abs(setupPath)
	if err != nil {
		return "", "", fmt.Errorf("setup path: %w", err)
	}
	dir := filepath.Join(filepath.Dir(abs), ".deploy-agent", setup.Name)
	mode := os.FileMode(0700)
	if runtime.GOOS == "windows" {
		mode = 0777
	}
	if err := os.MkdirAll(dir, mode); err != nil {
		return "", "", fmt.Errorf("setup store directory: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0700); err != nil {
			return "", "", fmt.Errorf("setup store permissions: %w", err)
		}
	}
	return filepath.Join(dir, "env.toml"), filepath.Join(dir, "secrets.store"), nil
}

// EnvList returns setup environment values in stable name order.
func EnvList(setupPath string) (map[string]string, error) {
	envFile, _, err := Paths(setupPath)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	if err := readTOML(envFile, &values); err != nil {
		return nil, err
	}
	return values, nil
}

// EnvSet stores a non-secret setup environment value.
func EnvSet(setupPath, name, value string) error {
	if err := validateEnvName(name); err != nil {
		return err
	}
	values, err := EnvList(setupPath)
	if err != nil {
		return err
	}
	values[name] = value
	envFile, _, err := Paths(setupPath)
	if err != nil {
		return err
	}
