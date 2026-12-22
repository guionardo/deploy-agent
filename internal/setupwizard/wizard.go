package setupwizard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
)

// Values contains the small set of declarations collected by the setup wizard.
type Values struct {
	ApplicationName string
	RuntimeProvider string
	Command         string
	Arguments       string
	Environment     string
	SetupName       string
	SourceProvider  string
	SourceURL       string
	Repository      string
	Release         string
	Asset           string
	SHA256          string
	Endpoint        string
	TokenRef        string
}

// Summary returns a review-safe description of the files the wizard will create.
func Summary(values Values) string {
	environmentCount := 0
	if strings.TrimSpace(values.Environment) != "" {
		environmentCount = len(strings.Split(strings.TrimSpace(values.Environment), "\n"))
	}
	token := "none"
	if values.TokenRef != "" {
		token = values.TokenRef
	}
	return fmt.Sprintf("Application: %s\nRuntime: %s\nExecutable: %s\nRelease source: %s\nEnvironment references: %d\nSource token reference: %s", values.ApplicationName, values.RuntimeProvider, values.Command, values.SourceProvider, environmentCount, token)
}

// Write validates and atomically publishes the files created by the wizard.
func Write(manifestPath, setupPath string, values Values) error {
	if manifestPath == setupPath {
		return errors.New("setup: manifest and setup paths must be different")
	}
	if _, err := os.Stat(manifestPath); err == nil {
		return fmt.Errorf("setup: %s already exists", manifestPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("setup: check manifest path: %w", err)
	}
	if _, err := os.Stat(setupPath); err == nil {
		return fmt.Errorf("setup: %s already exists", setupPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("setup: check setup path: %w", err)
	}

	manifest, err := manifestTOML(values)
	if err != nil {
		return err
	}
	manifestTemp, err := writeTemp(manifestPath, manifest)
	if err != nil {
		return err
	}
	defer os.Remove(manifestTemp)
	setupTemp, err := writeTemp(setupPath, setupTOML(values))
	if err != nil {
		return err
	}
	defer os.Remove(setupTemp)
	if err := config.Validate(manifestTemp, setupTemp); err != nil {
		return fmt.Errorf("setup: generated configuration is invalid: %w", err)
	}
	if err := os.Rename(manifestTemp, manifestPath); err != nil {
		return fmt.Errorf("setup: publish manifest: %w", err)
	}
	if err := os.Rename(setupTemp, setupPath); err != nil {
		_ = os.Remove(manifestPath)
		return fmt.Errorf("setup: publish setup: %w", err)
	}
	return nil
}

func writeTemp(path, contents string) (string, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("setup: create configuration directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".deploy-agent-setup-*")
	if err != nil {
		return "", fmt.Errorf("setup: create temporary configuration: %w", err)
	}
	tempName := temp.Name()
	if err := temp.Chmod(0600); err == nil {
		_, err = temp.WriteString(contents)
	} else {
		_ = temp.Close()
		_ = os.Remove(tempName)
		return "", fmt.Errorf("setup: protect temporary configuration: %w", err)
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tempName)
		return "", fmt.Errorf("setup: write temporary configuration: %w", err)
	}
	return tempName, nil
}

func manifestTOML(values Values) (string, error) {
	command := []string{quote(values.Command)}
	for _, argument := range strings.Split(values.Arguments, "\n") {
		if strings.TrimSpace(argument) != "" {
			command = append(command, quote(argument))
		}
	}
	environment, err := environmentTOML(values.Environment)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("schema-version = 1\n\n[application]\nname = %s\n\n[runtime]\nprovider = %s\n\n[process.web]\ncommand = [%s]\n%s\n[process.web.proxy.retry]\nmax-attempts = 2\nbackoff-ms = 50\nmax-backoff-ms = 500\n\n[process.web.restart]\nmax-attempts = 2\nbackoff-ms = 100\n", quote(values.ApplicationName), quote(values.RuntimeProvider), strings.Join(command, ", "), environment), nil
}

func environmentTOML(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	var builder strings.Builder
	builder.WriteString("[process.web.environment]\n")
	for _, line := range strings.Split(raw, "\n") {
		name, reference, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.TrimSpace(name) == "" || strings.TrimSpace(reference) == "" {
			return "", errors.New("setup: environment references must use NAME=env:NAME, NAME=secret:NAME, NAME=dotenv:NAME, or NAME=inherit:NAME")
		}
		fmt.Fprintf(&builder, "%s = %s\n", strings.TrimSpace(name), quote(reference))
	}
	return builder.String(), nil
}

func setupTOML(values Values) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "schema-version = 1\n\n[setup]\nname = %s\n", quote(values.SetupName))
	if values.SourceProvider != "none" {
		builder.WriteString("\n[source]\n")
		if values.SourceProvider != "http" {
			fmt.Fprintf(&builder, "provider = %s\n", quote(values.SourceProvider))
		}
		if values.SourceURL != "" {
			fmt.Fprintf(&builder, "url = %s\n", quote(values.SourceURL))
		}
		if values.Repository != "" {
			fmt.Fprintf(&builder, "repository = %s\n", quote(values.Repository))
		}
		if values.Release != "" {
			fmt.Fprintf(&builder, "release = %s\n", quote(values.Release))
		}
		if values.Asset != "" {
			fmt.Fprintf(&builder, "asset = %s\n", quote(values.Asset))
		}
		if values.Endpoint != "" {
			fmt.Fprintf(&builder, "endpoint = %s\n", quote(values.Endpoint))
		}
		if values.TokenRef != "" {
			fmt.Fprintf(&builder, "token = %s\n", quote("secret:"+values.TokenRef))
		}
		if values.SHA256 != "" {
			fmt.Fprintf(&builder, "sha256 = %s\n", quote(values.SHA256))
		}
	}
	return builder.String()
}

func quote(value string) string {
	return strconv.Quote(strings.TrimSpace(value))
}
