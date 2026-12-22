package release

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/guionardo/deploy-agent/internal/config"
)

const authorizationSchemaVersion = 1

// CandidateAuthorization records an operator decision bound to one candidate
// identity. It contains no release content or credentials.
type CandidateAuthorization struct {
	Version   int       `json:"version"`
	Candidate string    `json:"candidate"`
	Action    string    `json:"action"`
	DecidedAt time.Time `json:"decided_at"`
}

// SetCandidateAuthorization persists an approval or rejection for the current
// candidate. Prompt policy is required so manual and automatic modes cannot be
// mistaken for per-candidate approval.
func SetCandidateAuthorization(setupPath, action string) (CandidateAuthorization, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return CandidateAuthorization{}, err
	}
	if setup.Update.Mode != "prompt" {
		return CandidateAuthorization{}, errors.New("authorization: candidate decisions require prompt update policy")
	}
	if action != "approve" && action != "reject" {
		return CandidateAuthorization{}, errors.New("authorization: action must be approve or reject")
	}
	candidate, err := LoadCandidate(setupPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CandidateAuthorization{}, errors.New("authorization: no candidate is available")
		}
		return CandidateAuthorization{}, err
	}
	id, err := candidate.ID()
	if err != nil {
		return CandidateAuthorization{}, err
	}
	authorization := CandidateAuthorization{Version: authorizationSchemaVersion, Candidate: id, Action: action, DecidedAt: time.Now().UTC()}
	root, err := setupRoot(setupPath, setup.Name)
	if err != nil {
		return CandidateAuthorization{}, err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return CandidateAuthorization{}, fmt.Errorf("authorization: create state directory: %w", err)
	}
	data, err := json.MarshalIndent(authorization, "", "  ")
	if err != nil {
		return CandidateAuthorization{}, fmt.Errorf("authorization: encode: %w", err)
	}
	temp, err := os.CreateTemp(root, ".authorization-*")
	if err != nil {
		return CandidateAuthorization{}, fmt.Errorf("authorization: create temporary file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0600); err != nil {
		_ = temp.Close()
		return CandidateAuthorization{}, fmt.Errorf("authorization: protect temporary file: %w", err)
	}
	if _, err := temp.Write(append(data, '\n')); err != nil {
		_ = temp.Close()
		return CandidateAuthorization{}, fmt.Errorf("authorization: write: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return CandidateAuthorization{}, fmt.Errorf("authorization: sync: %w", err)
	}
	if err := temp.Close(); err != nil {
		return CandidateAuthorization{}, fmt.Errorf("authorization: close: %w", err)
	}
	if err := os.Rename(tempName, filepath.Join(root, "authorization.json")); err != nil {
		return CandidateAuthorization{}, fmt.Errorf("authorization: publish: %w", err)
	}
	return authorization, nil
}

// LoadCandidateAuthorization reads the current candidate decision.
func LoadCandidateAuthorization(setupPath string) (CandidateAuthorization, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return CandidateAuthorization{}, err
	}
	root, err := setupRoot(setupPath, setup.Name)
	if err != nil {
		return CandidateAuthorization{}, err
	}
	data, err := os.ReadFile(filepath.Join(root, "authorization.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CandidateAuthorization{}, os.ErrNotExist
		}
		return CandidateAuthorization{}, fmt.Errorf("authorization: read: %w", err)
	}
	var authorization CandidateAuthorization
	if err := json.Unmarshal(data, &authorization); err != nil {
		return CandidateAuthorization{}, errors.New("authorization: invalid authorization file")
	}
	if authorization.Version != authorizationSchemaVersion || authorization.Candidate == "" || (authorization.Action != "approve" && authorization.Action != "reject") || authorization.DecidedAt.IsZero() {
		return CandidateAuthorization{}, errors.New("authorization: invalid authorization record")
	}
	return authorization, nil
}

// CandidateApproved reports whether the persisted approval matches the current
// candidate identity. Missing or rejected decisions are not errors.
func CandidateApproved(setupPath string) (bool, error) {
	candidate, err := LoadCandidate(setupPath)
	if err != nil {
		return false, err
	}
	authorization, err := LoadCandidateAuthorization(setupPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if authorization.Action != "approve" {
		return false, nil
	}
	id, err := candidate.ID()
	if err != nil {
		return false, err
	}
	return authorization.Candidate == id, nil
}
