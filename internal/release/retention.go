package release

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/guionardo/deploy-agent/internal/config"
)

type releaseEntry struct {
	name    string
	modTime time.Time
}

func cleanup(setup config.Setup, releases, candidate string) error {
	if setup.RetainReleases < 1 {
		return nil
	}
	entries, err := os.ReadDir(releases)
	if err != nil {
		return fmt.Errorf("release retention: list releases: %w", err)
	}
	active := ""
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(releases), "active")); err == nil {
		active = strings.TrimSpace(string(data))
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("release retention: read active pointer: %w", err)
	}

	keep := map[string]bool{candidate: true}
	if active != "" {
		if filepath.Base(active) != active || active == "." || active == ".." || strings.ContainsRune(active, 0) || strings.ContainsAny(active, string(filepath.Separator)+"/\\") {
			return errors.New("release retention: invalid active pointer")
		}
		keep[active] = true
	}
	candidates := make([]releaseEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || keep[entry.Name()] {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("release retention: inspect %q: %w", entry.Name(), err)
		}
		candidates = append(candidates, releaseEntry{name: entry.Name(), modTime: info.ModTime()})
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].modTime.After(candidates[j].modTime)
	})
	remaining := setup.RetainReleases
	if active != candidate {
		remaining--
	}
	for _, entry := range candidates {
		if remaining > 0 {
			remaining--
			continue
		}
		if err := os.RemoveAll(filepath.Join(releases, entry.name)); err != nil {
			return fmt.Errorf("release retention: remove %q: %w", entry.name, err)
		}
		slog.Info("release removed", "digest", entry.name, "reason", "retention")
	}
	return nil
}
