package release

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListPreparedReleases(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	root := filepath.Join(dir, ".deploy-agent", "demo")
	releases := filepath.Join(root, "releases")
	require.NoError(t, os.MkdirAll(filepath.Join(releases, "b"), 0700))
	require.NoError(t, os.MkdirAll(filepath.Join(releases, "a"), 0700))
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	for _, name := range []string{"a", "b"} {
		require.NoError(t, os.WriteFile(filepath.Join(releases, name, "deploy-agent.toml"), []byte("schema-version=1\n"), 0600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "active"), []byte("b\n"), 0600))

	got, err := List(setup)
	require.NoError(t, err)
	aPath, err := filepath.EvalSymlinks(filepath.Join(releases, "a"))
	require.NoError(t, err)
	bPath, err := filepath.EvalSymlinks(filepath.Join(releases, "b"))
	require.NoError(t, err)
	require.Equal(t, []PreparedRelease{
		{Digest: "a", Path: aPath, Active: false},
		{Digest: "b", Path: bPath, Active: true},
	}, got)
}
