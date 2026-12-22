package release

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCandidateRoundTrip(t *testing.T) {
	setup := filepath.Join(t.TempDir(), "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	want := Candidate{
		Version:    candidateSchemaVersion,
		Provider:   "github-release",
		Repository: "owner/repo",
		Selector:   "latest",
		Asset:      "demo.zip",
		Release:    "v1.2.3",
		Digest:     "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		ObservedAt: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC),
	}
	require.NoError(t, SaveCandidate(setup, want))

	got, err := LoadCandidate(setup)
	require.NoError(t, err)
	require.Equal(t, want, got)
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(filepath.Dir(setup), ".deploy-agent", "demo", "candidate.json"))
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0600), info.Mode().Perm())
	}
}

func TestLoadCandidateWithoutFile(t *testing.T) {
	setup := filepath.Join(t.TempDir(), "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))

	_, err := LoadCandidate(setup)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestCandidateIDChangesWithDigest(t *testing.T) {
	candidate := Candidate{Version: candidateSchemaVersion, Provider: "http", ObservedAt: time.Now().UTC()}
	first, err := candidate.ID()
	require.NoError(t, err)
	candidate.Digest = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	second, err := candidate.ID()
	require.NoError(t, err)
	require.NotEqual(t, first, second)
}

func TestSaveCandidateRejectsMissingProvider(t *testing.T) {
	setup := filepath.Join(t.TempDir(), "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))

	err := SaveCandidate(setup, Candidate{Version: candidateSchemaVersion, ObservedAt: time.Now().UTC()})
	require.Error(t, err)
	require.False(t, errors.Is(err, os.ErrNotExist))
}
