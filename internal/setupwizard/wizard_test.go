package setupwizard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteCreatesValidatedConfiguration(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "deploy-agent.toml")
	setupPath := filepath.Join(dir, "setup.toml")
	values := Values{
		ApplicationName: "demo",
		RuntimeProvider: "generic",
		Command:         "demo-server",
		Arguments:       "--port\n9000",
		Environment:     "PUBLIC_URL=env:PUBLIC_URL\nAPI_TOKEN=secret:API_TOKEN",
		SetupName:       "demo",
		SourceProvider:  "github-release",
		Repository:      "owner/repo",
		Release:         "latest",
		Asset:           "demo.zip",
		SHA256:          "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	}

	require.NoError(t, Write(manifestPath, setupPath, values))
	manifest, err := os.ReadFile(manifestPath)
	require.NoError(t, err)
	setup, err := os.ReadFile(setupPath)
	require.NoError(t, err)
	require.Contains(t, string(manifest), `command = ["demo-server", "--port", "9000"]`)
	require.Contains(t, string(manifest), `[process.web.environment]`)
	require.Contains(t, string(manifest), `API_TOKEN = "secret:API_TOKEN"`)
	require.Contains(t, string(setup), `provider = "github-release"`)
	require.Contains(t, string(setup), `sha256 = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"`)
}

func TestWriteRejectsExistingConfiguration(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "deploy-agent.toml")
	setupPath := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(manifestPath, []byte("existing"), 0600))

	err := Write(manifestPath, setupPath, Values{})
	require.ErrorContains(t, err, "already exists")
}

func TestSetupTOMLOmitsUnusedSourceFields(t *testing.T) {
	contents := setupTOML(Values{SetupName: "demo", SourceProvider: "none"})
	require.NotContains(t, contents, "[source]")
	require.NotContains(t, contents, "sha256")
}

func TestManifestTOMLRejectsMalformedEnvironmentReference(t *testing.T) {
	_, err := manifestTOML(Values{Command: "demo-server", Environment: "BROKEN"})
	require.ErrorContains(t, err, "environment references")
}

func TestSummaryDoesNotIncludeSecretValues(t *testing.T) {
	summary := Summary(Values{ApplicationName: "demo", SourceProvider: "github-release", TokenRef: "API_TOKEN"})
	require.Contains(t, summary, "API_TOKEN")
	require.NotContains(t, summary, "secret-value")
}
