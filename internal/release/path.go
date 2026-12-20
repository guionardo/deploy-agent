package release

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
)

// PreparedManifest returns the manifest of a release owned by setupPath.
func PreparedManifest(setupPath, releaseDir string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	setupRoot, err := filepath.Abs(filepath.Dir(setupPath))
	if err != nil {
		return "", errors.New("release: invalid setup path")
	}
	expectedRoot, err := filepath.EvalSymlinks(filepath.Join(setupRoot, ".deploy-agent", setup.Name, "releases"))
	if err != nil {
		return "", errors.New("release: prepared releases directory is unavailable")
	}
	target, err := filepath.Abs(releaseDir)
	if err != nil {
		return "", errors.New("release: invalid release path")
	}
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		return "", errors.New("release: prepared release is unavailable")
	}
	relative, err := filepath.Rel(expectedRoot, target)
	if err != nil || relative == "." || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("release: path is outside prepared releases")
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		return "", errors.New("release: prepared release is not a directory")
	}
	manifest := filepath.Join(target, "deploy-agent.toml")
	info, err = os.Stat(manifest)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("release: prepared release manifest is missing")
	}
	return manifest, nil
}
