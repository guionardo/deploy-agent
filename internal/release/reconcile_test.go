package release

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRestart(t *testing.T) {
	pin := fmt.Sprintf("%x", sha256.Sum256([]byte("release")))
	for _, phase := range []string{"copying", "ready", "published", "corrupt", "legacy"} {
		t.Run(phase, func(t *testing.T) {
			dir := t.TempDir()
			cache, err := os.OpenRoot(dir)
			require.NoError(t, err)
			c := checkpoint{Version: 1, Digest: pin, Attempt: rand.Text()}
			source := filepath.Join(t.TempDir(), "private-source")
			switch phase {
			case "copying":
				require.NoError(t, c.record(cache, "copying"))
				require.NoError(t, cache.WriteFile(c.partial(), []byte("rel"), 0600))
				require.NoError(t, os.WriteFile(source, []byte("release"), 0600))
			case "ready", "published", "corrupt":
				require.NoError(t, c.record(cache, "ready"))
				require.NoError(t, cache.WriteFile(c.partial(), []byte("release"), 0600))
				if phase == "published" {
					require.NoError(t, cache.Link(c.partial(), pin))
				}
				if phase == "corrupt" {
					require.NoError(t, cache.WriteFile(c.partial(), []byte("wrong"), 0600))
				}
			case "legacy":
				require.NoError(t, cache.WriteFile(pin, []byte("release"), 0600))
			}
			require.NoError(t, cache.Close())
			cache, err = os.OpenRoot(dir)
			require.NoError(t, err)
			defer cache.Close()
			err = reconcile(cache, source, pin)
			if phase == "corrupt" {
				require.ErrorContains(t, err, "mismatch")
				require.NoFileExists(t, filepath.Join(dir, pin))
				return
			}
			require.NoError(t, err)
			require.NoFileExists(t, filepath.Join(dir, c.partial()))
			got, err := readCheckpoint(cache, pin)
			require.NoError(t, err)
			require.Equal(t, "staged", got.Phase)
			if phase == "ready" || phase == "published" {
				require.Equal(t, c.Attempt, got.Attempt)
			}
			if phase == "copying" {
				require.NotEqual(t, c.Attempt, got.Attempt)
			}
			data, err := cache.ReadFile(pin)
			require.NoError(t, err)
			require.Equal(t, "release", string(data))
			require.NoError(t, reconcile(cache, source, pin))
			again, err := readCheckpoint(cache, pin)
			require.NoError(t, err)
			require.Equal(t, got, again)
		})
	}
}

func TestInvalidCheckpoint(t *testing.T) {
	cache, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	defer cache.Close()
	pin := fmt.Sprintf("%x", sha256.Sum256(nil))
	for _, raw := range []string{"{", `{"version":2}`, `{"version":1,"attempt":"../unsafe"}`} {
		require.NoError(t, cache.WriteFile(pin+".json", []byte(raw), 0600))
		require.ErrorContains(t, reconcile(cache, "unused", pin), "checkpoint")
		data, err := cache.ReadFile(pin + ".json")
		require.NoError(t, err)
		require.Equal(t, raw, string(data))
	}
}
