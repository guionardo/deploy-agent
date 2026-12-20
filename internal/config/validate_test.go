package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadManifestProxyRetry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deploy-agent.toml")
	manifest := `schema-version = 1
[application]
name = "demo"
[runtime]
provider = "generic"
[process.web]
command = ["demo"]
[process.web.proxy.retry]
max-attempts = 3
backoff-ms = 100
max-backoff-ms = 1000
`
	require.NoError(t, os.WriteFile(path, []byte(manifest), 0600))

	loaded, err := LoadManifest(path)
	require.NoError(t, err)
	require.Equal(t, ProxyRetry{MaxAttempts: 3, BackoffMS: 100, MaxBackoffMS: 1000}, loaded.ProxyRetry)
}

func TestLoadManifestProxyRetryRejectsUnsafeBounds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deploy-agent.toml")
	manifest := `schema-version = 1
[application]
name = "demo"
[runtime]
provider = "generic"
[process.web]
command = ["demo"]
[process.web.proxy.retry]
max-attempts = 11
`
	require.NoError(t, os.WriteFile(path, []byte(manifest), 0600))

	_, err := LoadManifest(path)
	require.ErrorContains(t, err, "max-attempts")
}

func TestLoadManifestRestartPolicy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deploy-agent.toml")
	manifest := "schema-version = 1\n[application]\nname = \"demo\"\n[runtime]\nprovider = \"generic\"\n[process.web]\ncommand = [\"demo\"]\n[process.web.restart]\nmax-attempts = 4\nbackoff-ms = 250\n"
	require.NoError(t, os.WriteFile(path, []byte(manifest), 0600))

	loaded, err := LoadManifest(path)
	require.NoError(t, err)
	require.Equal(t, ProcessRestart{MaxAttempts: 4, BackoffMS: 250}, loaded.Restart)
}
