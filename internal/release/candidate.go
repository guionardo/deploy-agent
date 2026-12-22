package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/guionardo/deploy-agent/internal/config"
)

const candidateSchemaVersion = 1

// Candidate is provider-neutral metadata observed for a possible release.
// It contains no credentials, response bodies, or secret values.
type Candidate struct {
	Version    int       `json:"version"`
	Provider   string    `json:"provider"`
	Repository string    `json:"repository,omitempty"`
	Selector   string    `json:"selector,omitempty"`
	Asset      string    `json:"asset,omitempty"`
	Release    string    `json:"release,omitempty"`
	Digest     string    `json:"digest,omitempty"`
	ObservedAt time.Time `json:"observed_at"`
}

// ID returns a stable identifier for the observed candidate metadata.
func (c Candidate) ID() (string, error) {
	data, err := json.Marshal(struct {
		Provider   string `json:"provider"`
		Repository string `json:"repository,omitempty"`
		Selector   string `json:"selector,omitempty"`
		Asset      string `json:"asset,omitempty"`
		Release    string `json:"release,omitempty"`
		Digest     string `json:"digest,omitempty"`
	}{
		Provider:   c.Provider,
		Repository: c.Repository,
		Selector:   c.Selector,
		Asset:      c.Asset,
		Release:    c.Release,
		Digest:     c.Digest,
	})
	if err != nil {
		return "", fmt.Errorf("candidate: encode identity: %w", err)
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

// SaveCandidate atomically persists one setup-scoped candidate. The file uses
// 0600 permissions where supported; the setup-scoped directory remains the
// protection boundary on platforms that do not expose POSIX mode bits.
func SaveCandidate(setupPath string, candidate Candidate) error {
	if err := validateCandidate(candidate); err != nil {
		return err
	}
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return err
	}
	root, err := setupRoot(setupPath, setup.Name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return fmt.Errorf("candidate: create state directory: %w", err)
	}
	data, err := json.MarshalIndent(candidate, "", "  ")
	if err != nil {
		return fmt.Errorf("candidate: encode: %w", err)
	}
	temp, err := os.CreateTemp(root, ".candidate-*")
	if err != nil {
		return fmt.Errorf("candidate: create temporary file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0600); err != nil {
		_ = temp.Close()
		return fmt.Errorf("candidate: protect temporary file: %w", err)
	}
	if _, err := temp.Write(append(data, '\n')); err != nil {
		_ = temp.Close()
		return fmt.Errorf("candidate: write: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("candidate: sync: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("candidate: close: %w", err)
	}
	if err := os.Rename(tempName, filepath.Join(root, "candidate.json")); err != nil {
		return fmt.Errorf("candidate: publish: %w", err)
	}
	return nil
}

// LoadCandidate reads the setup-scoped candidate. os.ErrNotExist means none is persisted.
func LoadCandidate(setupPath string) (Candidate, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return Candidate{}, err
	}
	root, err := setupRoot(setupPath, setup.Name)
	if err != nil {
		return Candidate{}, err
	}
	data, err := os.ReadFile(filepath.Join(root, "candidate.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Candidate{}, os.ErrNotExist
		}
		return Candidate{}, fmt.Errorf("candidate: read: %w", err)
	}
	var candidate Candidate
	if err := json.Unmarshal(data, &candidate); err != nil {
		return Candidate{}, errors.New("candidate: invalid candidate file")
	}
	if err := validateCandidate(candidate); err != nil {
		return Candidate{}, err
	}
	return candidate, nil
}

func validateCandidate(candidate Candidate) error {
	if candidate.Version != candidateSchemaVersion {
		return errors.New("candidate: unsupported schema version")
	}
	if candidate.Provider == "" {
		return errors.New("candidate: provider is required")
	}
	if candidate.ObservedAt.IsZero() {
		return errors.New("candidate: observed_at is required")
	}
	return nil
}
