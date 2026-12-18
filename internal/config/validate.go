package config

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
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
	Update        struct {
		Retain *int `toml:"retain-releases"`
	}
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
	var local installation
	if err := decode(setupPath, &local); err != nil {
		return "", fmt.Errorf("setup: %w", err)
	}
	if local.SchemaVersion != 1 {
		return "", errors.New("setup: schema-version must be 1")
	}
	if strings.TrimSpace(local.Setup.Name) == "" {
		return "", errors.New("setup: setup.name is required")
	}
	if n := local.Update.Retain; n != nil && *n < 1 {
		return "", errors.New("setup: update.retain-releases must be positive")
	}
	if local.Source == nil {
		return "", nil
	}
	digest, err := hex.DecodeString(local.Source.SHA256)
	if err != nil || len(digest) != sha256.Size {
		return "", errors.New("setup: source.sha256 requires 64 hexadecimal digits")
	}
	return hex.EncodeToString(digest), nil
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
