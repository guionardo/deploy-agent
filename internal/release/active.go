package release

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
)

func Activate(setupPath, releaseDir string) error {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return err
	}
	guard, err := acquireReleaseLock(setupPath, setup.Name)
	if err != nil {
		return err
	}
	defer guard.Close()
	manifest, err := PreparedManifest(setupPath, releaseDir)
	if err != nil {
		return err
	}
	digest := filepath.Base(filepath.Dir(manifest))
	if digest == "" || digest == "." || digest == ".." || strings.ContainsAny(digest, string(filepath.Separator)+"/\\") {
		return errors.New("release: invalid prepared release name")
	}
	root, err := setupRoot(setupPath, setup.Name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return fmt.Errorf("release: create setup state: %w", err)
	}
	tmp, err := os.CreateTemp(root, ".active-*")
	if err != nil {
		return fmt.Errorf("release: create active pointer: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.WriteString(digest + "\n"); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("release: write active pointer: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("release: sync active pointer: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("release: close active pointer: %w", err)
	}
	if err := os.Rename(name, filepath.Join(root, "active")); err != nil {
		return fmt.Errorf("release: persist active pointer: %w", err)
	}
	slog.Info("release activated", "digest", digest)
	return nil
}

func ActiveManifest(setupPath string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	root, err := setupRoot(setupPath, setup.Name)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(root, "active"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errors.New("release: no active release")
		}
		return "", fmt.Errorf("release: read active pointer: %w", err)
	}
	digest := strings.TrimSpace(string(data))
	if digest == "" || digest == "." || digest == ".." || strings.ContainsAny(digest, string(filepath.Separator)+"/\\") {
		return "", errors.New("release: invalid active pointer")
	}
	return PreparedManifest(setupPath, filepath.Join(root, "releases", digest))
}

func setupRoot(setupPath, name string) (string, error) {
	abs, err := filepath.Abs(setupPath)
	if err != nil {
		return "", errors.New("release: invalid setup path")
	}
	return filepath.Join(filepath.Dir(abs), ".deploy-agent", name), nil
}
