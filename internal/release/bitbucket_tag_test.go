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

	"github.com/guionardo/deploy-agent/internal/setupstore"
	"github.com/stretchr/testify/require"
)

func TestFetchBitbucketTagStagesPinnedArtifact(t *testing.T) {
	body := []byte("tagged bitbucket artifact")
	digest := sha256.Sum256(body)
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		require.Equal(t, "/repositories/acme/demo/src/v1.2.3/dist/release.zip", r.URL.Path)
		_, _ = w.Write(body)
	}))
	defer server.Close()

	setupPath := filepath.Join(t.TempDir(), "setup.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n[source]\nprovider='bitbucket-tag'\nrepository='acme/demo'\nrelease='v1.2.3'\nasset='/dist/release.zip'\nsha256='"+hex.EncodeToString(digest[:])+"'\ntoken='secret:BITBUCKET_TOKEN'\nendpoint='"+server.URL+"'\n"), 0600))
	require.NoError(t, setupstore.SecretSet(setupPath, "BITBUCKET_TOKEN", "access-token"))

	state, err := fetchBitbucketTagAt(context.Background(), setupPath, "acme/demo", "v1.2.3", "/dist/release.zip", server.URL)
	require.NoError(t, err)
	require.NotEmpty(t, state)
	require.Equal(t, "Bearer access-token", gotAuth)
}
