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
	if runtime.GOOS == "windows" {
		base := filepath.Dir(abs)
		return filepath.Join(base, ".deploy-agent-"+setup.Name+"-env.toml"),
			filepath.Join(base, ".deploy-agent-"+setup.Name+"-secrets", "secrets.store"), nil
	}
	dir := filepath.Join(filepath.Dir(abs), ".deploy-agent", setup.Name)
	mode := os.FileMode(0700)
	if err := os.MkdirAll(dir, mode); err != nil {
		return "", "", fmt.Errorf("setup store directory: %w", err)
	}
	if err := os.Chmod(dir, mode); err != nil {
		return "", "", fmt.Errorf("setup store permissions: %w", err)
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
	return writeTOML(envFile, values)
}

// EnvUnset removes a non-secret setup environment value.
func EnvUnset(setupPath, name string) error {
	if err := validateEnvName(name); err != nil {
		return err
	}
	values, err := EnvList(setupPath)
	if err != nil {
		return err
	}
	delete(values, name)
	envFile, _, err := Paths(setupPath)
	if err != nil {
		return err
	}
	return writeTOML(envFile, values)
}

// SecretList returns secret names only. Values never cross this API boundary.
func SecretList(setupPath string) ([]string, error) {
	store, err := openSecretStore(setupPath)
	if err != nil {
		return nil, fmt.Errorf("open secret store: %w", err)
	}
	names := store.List()
	sort.Strings(names)
	return names, nil
}

// SecretSet stores a secret value in the encrypted setup vault.
func SecretSet(setupPath, name, value string) error {
	if err := validateSecretName(name); err != nil {
		return err
	}
	store, err := openSecretStore(setupPath)
	if err != nil {
		return fmt.Errorf("open secret store: %w", err)
	}
	if err := store.Set(name, value, 0); err != nil {
		return fmt.Errorf("set secret: %w", err)
	}
	return nil
}

// SecretUnset removes a secret without returning its value.
func SecretUnset(setupPath, name string) error {
	if err := validateSecretName(name); err != nil {
		return err
	}
	store, err := openSecretStore(setupPath)
	if err != nil {
		return fmt.Errorf("open secret store: %w", err)
	}
	if err := store.Delete(name); err != nil {
		return fmt.Errorf("unset secret: %w", err)
	}
	return nil
}

// SecretGet resolves a secret for process environment construction. It is not
// exposed by the CLI and errors never contain the secret value.
func SecretGet(setupPath, name string) (string, bool, error) {
	if err := validateSecretName(name); err != nil {
		return "", false, err
	}
	store, err := openSecretStore(setupPath)
	if err != nil {
		return "", false, fmt.Errorf("open secret store: %w", err)
	}
	value, exists, err := store.GetE(name)
	if err != nil {
		return "", false, fmt.Errorf("get secret: %w", err)
	}
	return value, exists, nil
}

func openSecretStore(setupPath string) (*gssecrets.Store, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return nil, err
	}
	_, secretFile, err := Paths(setupPath)
	if err != nil {
		return nil, err
	}
	if setup.SecretStore.Provider == "file" {
		return gssecrets.New(secretFile)
	}
	provider, err := gssecrets.NewOSKeyProvider(
		setup.SecretStore.Service,
		setup.SecretStore.Account,
	)
	if err != nil {
		return nil, fmt.Errorf("open OS secret provider: %w", err)
	}
	return gssecrets.New(secretFile, gssecrets.WithKeyProvider(provider))
}

func readTOML(path string, dst any) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return fmt.Errorf("open environment store: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat environment store: %w", err)
	}
	if info.Size() == 0 {
		return nil
	}
	if err := toml.NewDecoder(f).DisallowUnknownFields().Decode(dst); err != nil {
		return errors.New("invalid environment store")
	}
	return nil
}

func writeTOML(path string, values map[string]string) error {
	data, err := toml.Marshal(values)
	if err != nil {
		return fmt.Errorf("encode environment store: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".env-*")
	if err != nil {
		return fmt.Errorf("create environment store: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(0600); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("environment store permissions: %w", err)
		}
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write environment store: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync environment store: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close environment store: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("publish environment store: %w", err)
	}
	return nil
}

func validateEnvName(name string) error {
	if name == "" {
		return errors.New("environment name must be a valid variable name")
	}
	for i, r := range name {
		valid := r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9'
		if !valid {
			return errors.New("environment name must be a valid variable name")
		}
	}
	return nil
}

func validateSecretName(name string) error {
	if strings.TrimSpace(name) != name || name == "" || strings.ContainsRune(name, 0) {
		return errors.New("secret name must be non-empty and contain no surrounding whitespace")
	}
	return nil
}
