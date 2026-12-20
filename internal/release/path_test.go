package release

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPreparedManifestValidatesSetupOwnership(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	releases := filepath.Join(dir, ".deploy-agent", "demo", "releases")
	releaseDir := filepath.Join(releases, "digest")
	require.NoError(t, os.MkdirAll(releaseDir, 0700))
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	manifest := filepath.Join(releaseDir, "deploy-agent.toml")
	require.NoError(t, os.WriteFile(manifest, []byte("schema-version=1\n"), 0600))

	got, err := PreparedManifest(setup, releaseDir)
	require.NoError(t, err)
	expected, err := filepath.EvalSymlinks(manifest)
	require.NoError(t, err)
	require.Equal(t, expected, got)
}

func TestPreparedManifestRejectsOutsideAndIncompletePaths(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	releases := filepath.Join(dir, ".deploy-agent", "demo", "releases")
	require.NoError(t, os.MkdirAll(releases, 0700))
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))

	outside := filepath.Join(dir, "outside")
	require.NoError(t, os.MkdirAll(outside, 0700))
	_, err := PreparedManifest(setup, outside)
	require.ErrorContains(t, err, "outside prepared releases")

	incomplete := filepath.Join(releases, "incomplete")
	require.NoError(t, os.MkdirAll(incomplete, 0700))
	_, err = PreparedManifest(setup, incomplete)
	require.ErrorContains(t, err, "manifest is missing")
}
