// Package release stages local artifacts by their setup-authorized digest.
package release

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/guionardo/deploy-agent/internal/config"
)

// Check reports the observed state. An empty source makes this read-only.
func Check(setup, source string) (string, error) {
	pin, err := config.LoadSetup(setup)
	if err != nil {
		return "", err
	}
	if pin == "" {
		return "", errors.New("setup: source.sha256 is required for staging and status")
	}
	root, err := os.OpenRoot(filepath.Dir(setup))
	if err != nil {
		return "", err
	}
	defer root.Close()
	const dir = ".deploy-agent"
	info, err := root.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if source == "" {
			return "missing " + pin, nil
		}
		if err := root.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
		info, err = root.Lstat(dir)
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("expected a private .deploy-agent directory")
	}
	cache, err := root.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer cache.Close()
	info, err = cache.Lstat(pin)
	if errors.Is(err, os.ErrNotExist) {
		if source == "" {
			return "missing " + pin, nil
		}
		if err := stage(cache, source, pin); err != nil {
			return "", err
		}
		info, err = cache.Lstat(pin)
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("invalid staged artifact type")
	}
	f, err := cache.Open(pin)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := verify(io.Discard, f, pin); err != nil {
		return "", fmt.Errorf("staged artifact: %w", err)
	}
	return "staged " + pin, nil
}

func stage(cache *os.Root, source, pin string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("artifact must be a regular file")
	}
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()
	name := ".partial-" + rand.Text()
	tmp, err := cache.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer cache.Remove(name)
	err = verify(tmp, src, pin)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	// Publish without overwriting a concurrent winner. Check verifies the winner.
	if err := cache.Link(name, pin); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("publish staged artifact: %w", err)
	}
	return nil
}

func verify(dst io.Writer, src io.Reader, pin string) error {
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(dst, h), src); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != pin {
		return errors.New("SHA-256 mismatch")
	}
	return nil
}
