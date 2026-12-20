package release

import (
	"crypto/sha256"
	"fmt"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStage(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	src := filepath.Join(dir, "input")
	cache := filepath.Join(dir, ".deploy-agent")
	write := func(path, data string) { require.NoError(t, os.WriteFile(path, []byte(data), 0600)) }
	setPin := func(pin string) {
		write(setup, "schema-version=1\n[setup]\nname='test'\n[source]\nsha256='"+pin+"'\n")
	}
	pin := fmt.Sprintf("%x", sha256.Sum256([]byte("release")))
	target := filepath.Join(cache, pin)
	setPin("../unsafe")
	_, err := Check(setup, src)
	require.ErrorContains(t, err, "source.sha256")
	setPin(strings.ToUpper(pin))
	state, err := Check(setup, "")
	require.NoError(t, err)
	require.Equal(t, "missing "+pin, state)
	require.NoDirExists(t, cache)
	write(src, "wrong")
	_, err = Check(setup, src)
	require.ErrorContains(t, err, "mismatch")
	require.NoFileExists(t, target)
	entries, err := os.ReadDir(cache)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	require.FileExists(t, filepath.Join(cache, "staging.lock"))
	require.FileExists(t, target+".json")

	write(filepath.Join(cache, ".partial-interrupted"), "rel")
	write(src, "release")
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := Check(setup, src); results <- err }()
	}
	for range 2 {
		require.NoError(t, <-results)
	}
	require.NoError(t, os.Remove(src))
	state, err = Check(setup, src)
	require.NoError(t, err)
	require.Equal(t, "staged "+pin, state)
	setPin(strings.Repeat("0", 64))
	state, err = Check(setup, "")
	require.NoError(t, err)
	require.Equal(t, "missing "+strings.Repeat("0", 64), state)
	require.FileExists(t, target)
	setPin(pin)
	write(target, "corrupt")
	for _, path := range []string{"", src} {
		_, err = Check(setup, path)
		require.ErrorContains(t, err, "staged artifact: SHA-256 mismatch")
	}
}

func TestRejectLinkedCache(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='test'\n[source]\nsha256='"+strings.Repeat("a", 64)+"'"), 0600))
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, ".deploy-agent")); err != nil {
		t.Skip(err)
	}
	_, err := Check(setup, "")
	require.Error(t, err)
}
