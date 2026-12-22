package release

import (
	"context"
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

func TestDiscoverGitHubReleasePersistsCandidate(t *testing.T) {
	dir := t.TempDir()
	setup := writeDiscoverySetup(t, dir, "github-release", "owner/repo", "", "app.zip")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		require.Equal(t, "/repos/owner/repo/releases/latest", r.URL.Path)
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v1.2.3", "assets": []map[string]string{{"name": "app.zip", "digest": "sha256:" + strings.Repeat("a", 64)}}})
	}))
	defer server.Close()
	require.NoError(t, setupstore.SecretSet(setup, "GITHUB_TOKEN", "test-token"))

	candidate, err := discoverGitHubAt(context.Background(), setup, "owner/repo", "latest", "app.zip", server.URL)
	require.NoError(t, err)
	require.Equal(t, "v1.2.3", candidate.Release)
	require.Equal(t, strings.Repeat("a", 64), candidate.Digest)
	persisted, err := LoadCandidate(setup)
	require.NoError(t, err)
	require.Equal(t, candidate, persisted)
}

func TestDiscoverGitLabReleasePersistsCandidate(t *testing.T) {
	dir := t.TempDir()
	setup := writeDiscoverySetup(t, dir, "gitlab-release", "group/project", "", "app.zip")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "test-token", r.Header.Get("PRIVATE-TOKEN"))
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v2.0.0", "assets": map[string]any{"links": []map[string]string{{"name": "app.zip"}}}})
	}))
	defer server.Close()
	require.NoError(t, setupstore.SecretSet(setup, "GITLAB_TOKEN", "test-token"))

	candidate, err := discoverGitLabAt(context.Background(), setup, "group/project", "latest", "app.zip", server.URL)
	require.NoError(t, err)
	require.Equal(t, "gitlab-release", candidate.Provider)
	require.Equal(t, "v2.0.0", candidate.Release)
	require.Empty(t, candidate.Digest)
}

func TestDiscoverGiteaRejectsInvalidDigest(t *testing.T) {
	dir := t.TempDir()
	setup := writeDiscoverySetup(t, dir, "gitea-release", "owner/repo", "", "app.zip")
	require.NoError(t, setupstore.SecretSet(setup, "GITEA_TOKEN", "test-token"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v3.0.0", "assets": []map[string]string{{"name": "app.zip", "digest": "sha256:not-a-digest"}}})
	}))
	defer server.Close()

	_, err := discoverGiteaAt(context.Background(), setup, "owner/repo", "latest", "app.zip", server.URL)
	require.ErrorContains(t, err, "not a SHA-256 value")
	_, err = os.Stat(filepath.Join(dir, ".deploy-agent", "demo", "candidate.json"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func writeDiscoverySetup(t *testing.T, dir, provider, repository, endpoint, asset string) string {
	t.Helper()
	setup := filepath.Join(dir, "setup.toml")
	tokenName := strings.ToUpper(strings.Split(provider, "-")[0]) + "_TOKEN"
	content := "schema-version=1\n[source]\nprovider='" + provider + "'\nrepository='" + repository + "'\nasset='" + asset + "'\nsha256='" + strings.Repeat("b", 64) + "'\n"
	if endpoint != "" {
		content += "endpoint='" + endpoint + "'\n"
	}
	content += "token='secret:" + tokenName + "'\n[setup]\nname='demo'\n"
	require.NoError(t, os.WriteFile(setup, []byte(content), 0600))
	return setup
}
