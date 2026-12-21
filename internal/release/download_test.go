package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFetchDownloadsAndStagesVerifiedArtifact(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	body := []byte("release artifact")
	hash := sha256.Sum256(body)
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nsha256='"+hex.EncodeToString(hash[:])+"'\n[setup]\nname='demo'\n"), 0600))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer server.Close()

	state, err := Fetch(context.Background(), setup, server.URL+"/release.zip")
	require.NoError(t, err)
	require.Equal(t, "staged "+hex.EncodeToString(hash[:]), state)
}

func TestFetchRejectsDigestMismatch(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nsha256='"+strings.Repeat("0", 64)+"'\n[setup]\nname='demo'\n"), 0600))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("unexpected artifact"))
	}))
	defer server.Close()

	_, err := Fetch(context.Background(), setup, server.URL+"/release.zip")
	require.ErrorContains(t, err, "SHA-256 mismatch")
}

func TestFetchRejectsRemoteHTTP(t *testing.T) {
	_, err := Fetch(context.Background(), filepath.Join(t.TempDir(), "setup.toml"), "http://collector.example/release.zip")
	require.ErrorContains(t, err, "must use HTTPS")
}

func TestFetchRejectsRedirectsForGenericHTTP(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	body := []byte("redirected artifact")
	hash := sha256.Sum256(body)
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nsha256='"+hex.EncodeToString(hash[:])+"'\n[setup]\nname='demo'\n"), 0600))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/payload", http.StatusFound)
	}))
	defer server.Close()

	_, err := Fetch(context.Background(), setup, server.URL+"/release.zip")
	require.ErrorContains(t, err, "HTTP 302")
}
