// Package release prepares verified application archives for activation.
package release

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
)

// Prepare verifies the staged archive and extracts it into a private release
// directory. It does not activate the release or change the current process.
func Prepare(setupPath string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	pin := setup.SourceSHA256
	if pin == "" {
		return "", errors.New("setup: source.sha256 is required for preparation")
	}
	root, err := filepath.Abs(filepath.Dir(setupPath))
	if err != nil {
		return "", fmt.Errorf("setup path: %w", err)
	}
	staged := filepath.Join(root, ".deploy-agent", pin)
	if err := verifyFile(staged, pin); err != nil {
		return "", fmt.Errorf("staged artifact: %w", err)
	}
	archive, err := zip.OpenReader(staged)
	if err != nil {
		return "", fmt.Errorf("open staged archive: %w", err)
	}
	defer archive.Close()

	releases := filepath.Join(root, ".deploy-agent", setup.Name, "releases")
	if err := os.MkdirAll(releases, 0700); err != nil {
		return "", fmt.Errorf("release directory: %w", err)
	}
	guard, err := acquireReleaseLock(setupPath, setup.Name)
	if err != nil {
		return "", err
	}
	defer guard.Close()
	destination := filepath.Join(releases, pin)
	if info, err := os.Lstat(destination); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("release is already prepared but invalid")
		}
		if _, err := PreparedManifest(setupPath, destination); err != nil {
			return "", fmt.Errorf("release is already prepared but invalid: %w", err)
		}
		slog.Info("release already prepared", "digest", pin)
		return destination, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	temporary, err := os.MkdirTemp(releases, ".prepare-*")
	if err != nil {
		return "", fmt.Errorf("temporary release directory: %w", err)
	}
	defer os.RemoveAll(temporary)
	if err := extractArchive(temporary, archive.File); err != nil {
		return "", err
	}
	if err := os.Rename(temporary, destination); err != nil {
		return "", fmt.Errorf("publish prepared release: %w", err)
	}
	if err := cleanup(setup, releases, pin); err != nil {
		return "", err
	}
	slog.Info("release prepared", "digest", pin)
	return destination, nil
}

func verifyFile(filename, pin string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != pin {
		return errors.New("SHA-256 mismatch")
	}
	return nil
}

func extractArchive(destination string, entries []*zip.File) error {
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		name, err := safeArchiveName(entry.Name)
		if err != nil {
			return err
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("archive contains duplicate path %q", entry.Name)
		}
		seen[name] = struct{}{}

		info := entry.FileInfo()
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() && !info.IsDir() {
			return fmt.Errorf("archive contains unsupported entry %q", entry.Name)
		}
		target := filepath.Join(destination, filepath.FromSlash(name))
		if info.IsDir() {
			if err := os.MkdirAll(target, 0700); err != nil {
				return fmt.Errorf("create directory %q: %w", entry.Name, err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return fmt.Errorf("create parent for %q: %w", entry.Name, err)
		}
		source, err := entry.Open()
		if err != nil {
			return fmt.Errorf("open archive entry %q: %w", entry.Name, err)
		}
		file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			_ = source.Close()
			return fmt.Errorf("create archive entry %q: %w", entry.Name, err)
		}
		_, copyErr := io.Copy(file, source)
		closeErr := errors.Join(file.Close(), source.Close())
		if err := errors.Join(copyErr, closeErr); err != nil {
			return fmt.Errorf("extract archive entry %q: %w", entry.Name, err)
		}
		mode := info.Mode().Perm()
		if mode == 0 {
			mode = 0600
		}
		if err := os.Chmod(target, mode); err != nil {
			return fmt.Errorf("set archive entry permissions %q: %w", entry.Name, err)
		}
	}
	return nil
}

func safeArchiveName(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, '\\') || path.IsAbs(name) {
		return "", fmt.Errorf("archive contains unsafe path %q", name)
	}
	clean := path.Clean(name)
	if clean == "." || clean != name || strings.HasPrefix(clean, "../") || clean == ".." {
		return "", fmt.Errorf("archive contains unsafe path %q", name)
	}
	local := filepath.FromSlash(clean)
	if !filepath.IsLocal(local) {
		return "", fmt.Errorf("archive contains unsafe path %q", name)
	}
	return clean, nil
}
