package environment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guionardo/deploy-agent/internal/setupstore"
	"github.com/stretchr/testify/require"
)

func TestResolveDeclaredSources(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	manifestPath := filepath.Join(dir, "deploy-agent.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, setupstore.EnvSet(setupPath, "PUBLIC_URL", "https://example.test"))
	require.NoError(t, setupstore.SecretSet(setupPath, "API_TOKEN", "sensitive-value"))
	require.NoError(t, os.WriteFile(manifestPath, []byte(`schema-version=1
[application]
name='demo'
[runtime]
provider='generic'
[process.web]
command=['demo-server']
[process.web.environment]
PUBLIC_URL='env:PUBLIC_URL'
API_TOKEN='secret:API_TOKEN'
PORT='inherit:PORT'
`), 0600))

	values, err := Resolve(manifestPath, setupPath, map[string]string{"PORT": "8080", "UNUSED": "ignored"})
	require.NoError(t, err)
	require.Equal(t, map[string]string{
		"PUBLIC_URL": "https://example.test",
		"API_TOKEN":  "sensitive-value",
		"PORT":       "8080",
	}, values)
}

func TestResolveMissingSecretDoesNotEchoValue(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	manifestPath := filepath.Join(dir, "deploy-agent.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, os.WriteFile(manifestPath, []byte(`schema-version=1
[application]
name='demo'
[runtime]
provider='generic'
[process.web]
command=['demo-server']
[process.web.environment]
API_TOKEN='secret:API_TOKEN'
`), 0600))

	_, err := Resolve(manifestPath, setupPath, nil)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "sensitive-value")
	require.NotContains(t, err.Error(), "API_TOKEN=")
	require.True(t, strings.Contains(err.Error(), "not configured"))
}

func TestResolveDeclaredDotenv(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	manifestPath := filepath.Join(dir, "deploy-agent.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app.env"), []byte("PORT=8080\nexport MODE=production\nQUOTED=\"hello world\"\n"), 0600))
	require.NoError(t, os.WriteFile(manifestPath, []byte(`schema-version=1
[application]
name='demo'
[runtime]
provider='generic'
[process.web]
command=['demo-server']
dotenv=['app.env']
[process.web.environment]
PORT='dotenv:PORT'
MODE='dotenv:MODE'
QUOTED='dotenv:QUOTED'
`), 0600))

	values, err := Resolve(manifestPath, setupPath, nil)
	require.NoError(t, err)
	require.Equal(t, map[string]string{"PORT": "8080", "MODE": "production", "QUOTED": "hello world"}, values)
}

func TestApplyUsesOnlyAllowlistedBaseEnvironment(t *testing.T) {
	result, err := Apply(
		[]string{"PATH=/bin", "PORT=80", "PORT=81"},
		map[string]string{"PORT": "8080", "API_TOKEN": "sensitive-value"},
	)
	require.NoError(t, err)
	require.Equal(t, []string{"PATH=/bin", "PORT=8080", "API_TOKEN=sensitive-value"}, result)
}

func TestApplyRejectsNULValues(t *testing.T) {
	_, err := Apply(nil, map[string]string{"TOKEN": "bad\x00value"})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "bad")
}
