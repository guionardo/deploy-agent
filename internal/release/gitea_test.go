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
	"testing"

	"github.com/guionardo/deploy-agent/internal/setupstore"
	"github.com/stretchr/testify/require"
)

func TestFetchGiteaResolvesPinnedAsset(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	body := []byte("gitea artifact")
	hash := sha256.Sum256(body)
	pin := hex.EncodeToString(hash[:])
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nprovider='gitea-release'\nrepository='owner/repo'\nendpoint='https://gitea.example.test'\nasset='app.zip'\ntoken='secret:GITEA_TOKEN'\nsha256='"+pin+"'\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, setupstore.SecretSet(setup, "GITEA_TOKEN", "test-token"))
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token test-token" {
			http.Error(w, "missing token", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{"assets": []map[string]string{{"name": "app.zip", "browser_download_url": server.URL + "/download/app.zip", "digest": "sha256:" + pin}}})
		case "/download/app.zip":
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	state, err := fetchGiteaAt(context.Background(), setup, "owner/repo", "latest", "app.zip", server.URL+"/api/v1")
	require.NoError(t, err)
	require.Equal(t, "staged "+pin, state)
}
