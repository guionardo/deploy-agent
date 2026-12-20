package config

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type manifest struct {
	SchemaVersion int `toml:"schema-version"`
	Application   struct{ Name string }
	Runtime       struct{ Provider, Version string }
	Process       struct {
		Web struct {
			Command []string
			Health  *struct{ Path string }
		}
	}
}

type installation struct {
	Source        *struct{ SHA256 string }
	SchemaVersion int `toml:"schema-version"`
	Setup         struct{ Name string }
	Secrets       struct {
		Provider string
		Service  string
		Account  string
	}
	Update struct {
		Retain *int `toml:"retain-releases"`
	}
}

// Setup contains the local identity and release pin used by setup-scoped
// stores.
type Setup struct {
	Name         string
	SourceSHA256 string
	SecretStore  SecretStore
}

// SecretStore selects the setup's encrypted secret-key provider.
type SecretStore struct {
	Provider string
	Service  string
	Account  string
}

// Validate checks the two v1 documents without loading a runtime or resolving secrets.
func Validate(manifestPath, setupPath string) error {
	var app manifest
	if err := decode(manifestPath, &app); err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	if app.SchemaVersion != 1 {
		return errors.New("manifest: schema-version must be 1")
	}
	if strings.TrimSpace(app.Application.Name) == "" {
		return errors.New("manifest: application.name is required")
	}
	if strings.TrimSpace(app.Runtime.Provider) == "" {
		return errors.New("manifest: runtime.provider is required")
	}
	web := app.Process.Web
	if len(web.Command) == 0 || strings.TrimSpace(web.Command[0]) == "" {
		return errors.New("manifest: process.web.command requires an executable")
	}
	for _, arg := range web.Command {
		if strings.ContainsRune(arg, 0) {
			return errors.New("manifest: process.web.command contains a NUL byte")
		}
	}
	if h := web.Health; h != nil {
		u, err := url.ParseRequestURI(h.Path)
		if err != nil || !strings.HasPrefix(h.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(h.Path, " #?") {
			return errors.New("manifest: process.web.health.path must be an absolute URL path")
		}
	}
	_, err := LoadSetup(setupPath)
	return err
}

// LoadSetup validates local policy and returns the optional artifact pin.
func LoadSetup(setupPath string) (string, error) {
	setup, err := LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	return setup.SourceSHA256, nil
}

// LoadSetupConfig validates local policy and returns setup identity and pin.
func LoadSetupConfig(setupPath string) (Setup, error) {
	var local installation
	if err := decode(setupPath, &local); err != nil {
		return Setup{}, fmt.Errorf("setup: %w", err)
	}
	if local.SchemaVersion != 1 {
		return Setup{}, errors.New("setup: schema-version must be 1")
	}
	if strings.TrimSpace(local.Setup.Name) == "" {
		return Setup{}, errors.New("setup: setup.name is required")
	}
	if filepath.Base(local.Setup.Name) != local.Setup.Name || local.Setup.Name == "." || local.Setup.Name == ".." || strings.ContainsRune(local.Setup.Name, 0) {
		return Setup{}, errors.New("setup: setup.name must be a single safe path component")
	}
	if n := local.Update.Retain; n != nil && *n < 1 {
		return Setup{}, errors.New("setup: update.retain-releases must be positive")
	}
	setup := Setup{
		Name: local.Setup.Name,
		SecretStore: SecretStore{
			Provider: local.Secrets.Provider,
			Service:  local.Secrets.Service,
			Account:  local.Secrets.Account,
		},
	}
	if setup.SecretStore.Provider == "" {
		setup.SecretStore.Provider = "file"
	}
	if setup.SecretStore.Provider != "file" && setup.SecretStore.Provider != "os" {
		return Setup{}, errors.New("setup: secrets.provider must be file or os")
	}
	if setup.SecretStore.Service == "" {
		setup.SecretStore.Service = "deploy-agent"
	}
	if setup.SecretStore.Account == "" {
		setup.SecretStore.Account = setup.Name
	}
	if setup.SecretStore.Provider == "os" && (setup.SecretStore.Service == "" || setup.SecretStore.Account == "") {
		return Setup{}, errors.New("setup: os secret provider requires secrets.service and secrets.account")
	}
	if local.Source == nil {
		return setup, nil
	}
	digest, err := hex.DecodeString(local.Source.SHA256)
	if err != nil || len(digest) != sha256.Size {
		return Setup{}, errors.New("setup: source.sha256 requires 64 hexadecimal digits")
	}
	setup.SourceSHA256 = hex.EncodeToString(digest)
	return setup, nil
}

func decode(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := toml.NewDecoder(f).DisallowUnknownFields().Decode(dst); err != nil {
		// TOML errors can include the offending input, including credentials.
		var syntax *toml.DecodeError
		if errors.As(err, &syntax) {
			line, col := syntax.Position()
			return fmt.Errorf("invalid TOML at %d:%d", line, col)
		}
		return errors.New("cannot decode TOML or unknown field")
	}
	return nil
}
