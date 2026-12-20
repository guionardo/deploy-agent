package release

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
)

type PreparedRelease struct {
	Digest string
	Path   string
	Active bool
}

func List(setupPath string) ([]PreparedRelease, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return nil, err
	}
	root, err := setupRoot(setupPath, setup.Name)
	if err != nil {
		return nil, err
	}
	active := ""
	if data, err := os.ReadFile(filepath.Join(root, "active")); err == nil {
		active = strings.TrimSpace(string(data))
		if !validReleaseName(active) {
			return nil, errors.New("release: invalid active pointer")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("release: read active pointer: %w", err)
	}
	releasesRoot := filepath.Join(root, "releases")
	entries, err := os.ReadDir(releasesRoot)
	if errors.Is(err, os.ErrNotExist) {
		return []PreparedRelease{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("release: list prepared releases: %w", err)
	}
	result := make([]PreparedRelease, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		manifest, err := PreparedManifest(setupPath, filepath.Join(releasesRoot, entry.Name()))
		if err != nil {
			return nil, err
		}
		result = append(result, PreparedRelease{Digest: entry.Name(), Path: filepath.Dir(manifest), Active: entry.Name() == active})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Digest < result[j].Digest })
	return result, nil
}

func validReleaseName(name string) bool {
	return name != "" && filepath.Base(name) == name && name != "." && name != ".." && !strings.ContainsRune(name, 0) && !strings.ContainsAny(name, string(filepath.Separator)+"/\\")
}
