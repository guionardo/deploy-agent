package release

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestActivateAndActiveManifest(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	releaseDir := filepath.Join(dir, ".deploy-agent", "demo", "releases", "digest")
	require.NoError(t, os.MkdirAll(releaseDir, 0700))
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	manifest := filepath.Join(releaseDir, "deploy-agent.toml")
	require.NoError(t, os.WriteFile(manifest, []byte("schema-version=1\n"), 0600))

	require.NoError(t, Activate(setup, releaseDir))
	got, err := ActiveManifest(setup)
	require.NoError(t, err)
	expected, err := filepath.EvalSymlinks(manifest)
	require.NoError(t, err)
	require.Equal(t, expected, got)
}

func TestActiveManifestRejectsMissingAndInvalidPointer(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	root := filepath.Join(dir, ".deploy-agent", "demo")
	require.NoError(t, os.MkdirAll(root, 0700))
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))

	_, err := ActiveManifest(setup)
	require.ErrorContains(t, err, "no active release")

	require.NoError(t, os.WriteFile(filepath.Join(root, "active"), []byte("../outside\n"), 0600))
	_, err = ActiveManifest(setup)
	require.ErrorContains(t, err, "invalid active pointer")
}
