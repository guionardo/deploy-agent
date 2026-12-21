package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFetchConfiguredDispatchesHTTPProvider(t *testing.T) {
	body := []byte("configured artifact")
	digest := sha256.Sum256(body)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer server.Close()

	setup := filepath.Join(t.TempDir(), "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nurl='"+server.URL+"/release.zip'\nsha256='"+hex.EncodeToString(digest[:])+"'\n[setup]\nname='demo'\n"), 0600))

	state, err := FetchConfigured(context.Background(), setup)
	require.NoError(t, err)
	require.Equal(t, "staged "+hex.EncodeToString(digest[:]), state)
}

func TestReconcileConfiguredDoesNotDownloadVerifiedDigestAgain(t *testing.T) {
	body := []byte("configured artifact")
	digest := sha256.Sum256(body)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write(body)
	}))
	defer server.Close()

	setup := filepath.Join(t.TempDir(), "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nurl='"+server.URL+"/release.zip'\nsha256='"+hex.EncodeToString(digest[:])+"'\n[setup]\nname='demo'\n"), 0600))

	for range 2 {
		state, err := ReconcileConfigured(context.Background(), setup)
		require.NoError(t, err)
		require.Equal(t, "staged "+hex.EncodeToString(digest[:]), state)
	}
	require.Equal(t, 1, requests)
}
