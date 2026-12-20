package release

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAcquireReleaseLockSerializesOperations(t *testing.T) {
	setup := filepath.Join(t.TempDir(), "setup.toml")
	first, err := acquireReleaseLock(setup, "demo")
	require.NoError(t, err)

	acquired := make(chan struct{})
	go func() {
		second, err := acquireReleaseLock(setup, "demo")
		if err == nil {
			_ = second.Close()
		}
		close(acquired)
	}()

	select {
	case <-acquired:
		t.Fatal("second release operation acquired the lock too early")
	case <-time.After(50 * time.Millisecond):
	}
	require.NoError(t, first.Close())

	select {
	case <-acquired:
	case <-time.After(time.Second):
		t.Fatal("second release operation did not acquire the lock")
	}
}
