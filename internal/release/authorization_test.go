package release

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSetCandidateAuthorizationBindsDecisionToCandidate(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n[update]\npolicy='prompt'\n"), 0600))
	candidate := Candidate{Version: candidateSchemaVersion, Provider: "github-release", Repository: "owner/repo", Release: "v1.2.3", ObservedAt: nowUTC()}
	require.NoError(t, SaveCandidate(setup, candidate))

	authorization, err := SetCandidateAuthorization(setup, "approve")
	require.NoError(t, err)
	id, err := candidate.ID()
	require.NoError(t, err)
	require.Equal(t, id, authorization.Candidate)
	require.Equal(t, "approve", authorization.Action)
	loaded, err := LoadCandidateAuthorization(setup)
	require.NoError(t, err)
	require.Equal(t, authorization, loaded)
	approved, err := CandidateApproved(setup)
	require.NoError(t, err)
	require.True(t, approved)

	_, err = SetCandidateAuthorization(setup, "reject")
	require.NoError(t, err)
	approved, err = CandidateApproved(setup)
	require.NoError(t, err)
	require.False(t, approved)
}

func TestSetCandidateAuthorizationRequiresPromptPolicyAndCandidate(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	_, err := SetCandidateAuthorization(setup, "approve")
	require.ErrorContains(t, err, "prompt update policy")

	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n[update]\npolicy='prompt'\n"), 0600))
	_, err = SetCandidateAuthorization(setup, "approve")
	require.ErrorContains(t, err, "no candidate")
}

func nowUTC() time.Time { return time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC) }
