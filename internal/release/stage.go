// Package release stages local artifacts by their setup-authorized digest.
package release

import (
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
	if source != "" {
		if err := reconcile(cache, source, pin); err != nil {
			return "", err
		}
		return "staged " + pin, nil
	}
	ok, err := verified(cache, pin, pin)
	if err != nil {
		return "", err
	}
	if !ok {
		return "missing " + pin, nil
	}
	return "staged " + pin, nil
}

func verified(cache *os.Root, name, pin string) (bool, error) {
	info, err := cache.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("invalid staged artifact type")
	}
	f, err := cache.Open(name)
	if err != nil {
		return false, err
	}
	defer f.Close()
	if err := verify(io.Discard, f, pin); err != nil {
		return false, fmt.Errorf("staged artifact: %w", err)
	}
	return true, nil
}

func stage(cache *os.Root, source, pin, name string) error {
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
	tmp, err := cache.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = verify(tmp, src, pin)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func publish(cache *os.Root, name, pin string) error {
	// A link never replaces an existing artifact. Verify whatever won.
	if err := cache.Link(name, pin); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("publish staged artifact: %w", err)
	}
	ok, err := verified(cache, pin, pin)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("published artifact disappeared")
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
