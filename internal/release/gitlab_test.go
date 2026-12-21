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

func TestFetchGitLabResolvesPinnedAsset(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	body := []byte("gitlab artifact")
	hash := sha256.Sum256(body)
	pin := hex.EncodeToString(hash[:])
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nprovider='gitlab-release'\nrepository='group/project'\nasset='app.zip'\ntoken='secret:GITLAB_TOKEN'\nsha256='"+pin+"'\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, setupstore.SecretSet(setup, "GITLAB_TOKEN", "test-token"))
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "test-token" {
			http.Error(w, "missing token", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v4/projects/group/project/releases/permalink/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v1.2.3", "assets": map[string]any{"links": []map[string]string{{"name": "app.zip", "direct_asset_url": server.URL + "/download/app.zip"}}}})
		case "/download/app.zip":
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	state, err := fetchGitLabAt(context.Background(), setup, "group/project", "latest", "app.zip", server.URL+"/api/v4")
	require.NoError(t, err)
	require.Equal(t, "staged "+pin, state)
}
