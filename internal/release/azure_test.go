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

func TestFetchAzureGitTagDownloadsPinnedItem(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	body := []byte("azure artifact")
	hash := sha256.Sum256(body)
	pin := hex.EncodeToString(hash[:])
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[source]\nprovider='azure-git-tag'\nrepository='org/project/repo'\nendpoint='https://dev.azure.com'\nrelease='v1.2.3'\nasset='/dist/app.zip'\ntoken='secret:AZURE_PAT'\nsha256='"+pin+"'\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, setupstore.SecretSet(setup, "AZURE_PAT", "test-pat"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(":test-pat"))
		if r.Header.Get("Authorization") != wantAuth || r.URL.Query().Get("path") != "/dist/app.zip" || r.URL.Query().Get("versionDescriptor.version") != "v1.2.3" {
			http.Error(w, "invalid request", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write(body)
	}))
	defer server.Close()

	loaded := setup
	text, err := os.ReadFile(setup)
	require.NoError(t, err)
	text = []byte(string(text))
	text = []byte(strings.Replace(string(text), "https://dev.azure.com", server.URL, 1))
	require.NoError(t, os.WriteFile(loaded, text, 0600))

	state, err := FetchAzureGitTag(context.Background(), setup, "org/project/repo", "v1.2.3", "/dist/app.zip")
	require.NoError(t, err)
	require.Equal(t, "staged "+pin, state)
}
