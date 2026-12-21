package release

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guionardo/deploy-agent/internal/setupstore"
	"github.com/stretchr/testify/require"
)

func TestFetchAzureArtifactDownloadsPinnedNuGetPackage(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	body := []byte("azure nuget package")
	hash := sha256.Sum256(body)
	pin := hex.EncodeToString(hash[:])
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nprovider='azure-artifact'\nrepository='org/project/feed'\nendpoint='https://pkgs.dev.azure.com'\nrelease='1.2.3'\nasset='deploy-agent'\ntoken='secret:AZURE_PAT'\nsha256='"+pin+"'\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, setupstore.SecretSet(setup, "AZURE_PAT", "test-pat"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(":test-pat"))
		if r.Header.Get("Authorization") != wantAuth || r.URL.Path != "/org/project/_apis/packaging/feeds/feed/nuget/packages/deploy-agent/versions/1.2.3/content" {
			http.Error(w, "invalid request", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write(body)
	}))
	defer server.Close()
	text, err := os.ReadFile(setup)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(setup, []byte(strings.Replace(string(text), "https://pkgs.dev.azure.com", server.URL, 1)), 0600))

	state, err := FetchAzureArtifact(context.Background(), setup, "org/project/feed", "1.2.3", "deploy-agent")
	require.NoError(t, err)
	require.Equal(t, "staged "+pin, state)
}
