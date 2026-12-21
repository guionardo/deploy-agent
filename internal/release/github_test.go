package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guionardo/deploy-agent/internal/setupstore"
	"github.com/stretchr/testify/require"
)

func TestFetchGitHubResolvesPinnedAsset(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	body := []byte("github artifact")
	hash := sha256.Sum256(body)
	pin := hex.EncodeToString(hash[:])
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nprovider='github-release'\nrepository='owner/repo'\nrelease='latest'\nasset='app.zip'\ntoken='secret:GITHUB_TOKEN'\nsha256='"+pin+"'\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, setupstore.SecretSet(setup, "GITHUB_TOKEN", "test-token"))
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(w, "missing token", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/repos/owner/repo/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v1.2.3", "assets": []map[string]string{{"name": "app.zip", "browser_download_url": server.URL + "/download/app.zip", "digest": "sha256:" + pin}}})
		case "/download/app.zip":
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	state, err := fetchGitHubAt(context.Background(), setup, "owner/repo", "latest", "app.zip", server.URL)
	require.NoError(t, err)
	require.Equal(t, "staged "+pin, state)
}

func TestFetchGitHubRejectsUnpinnedAsset(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nprovider='github-release'\nrepository='owner/repo'\nasset='app.zip'\nsha256='"+strings.Repeat("a", 64)+"'\n[setup]\nname='demo'\n"), 0600))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"assets": []map[string]string{{"name": "app.zip", "browser_download_url": "https://example.test/app.zip", "digest": "sha256:" + strings.Repeat("b", 64)}}})
	}))
	defer server.Close()

	_, err := fetchGitHubAt(context.Background(), setup, "owner/repo", "latest", "app.zip", server.URL)
	require.ErrorContains(t, err, "does not match")
}

func TestFetchGitHubFollowsApprovedAssetRedirect(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	body := []byte("redirected github artifact")
	hash := sha256.Sum256(body)
	pin := hex.EncodeToString(hash[:])
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nprovider='github-release'\nrepository='owner/repo'\nasset='app.zip'\nsha256='"+pin+"'\n[setup]\nname='demo'\n"), 0600))
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/repo/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{"assets": []map[string]string{{"name": "app.zip", "browser_download_url": server.URL + "/download/app.zip", "digest": "sha256:" + pin}}})
		case "/download/app.zip":
			http.Redirect(w, r, "/payload", http.StatusFound)
		case "/payload":
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	state, err := fetchGitHubAt(context.Background(), setup, "owner/repo", "latest", "app.zip", server.URL)
	require.NoError(t, err)
	require.Equal(t, "staged "+pin, state)
}
