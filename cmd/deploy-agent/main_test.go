package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	adminservice "github.com/guionardo/deploy-agent/internal/admin"
	"github.com/guionardo/deploy-agent/internal/release"
	"github.com/guionardo/deploy-agent/internal/setupstore"
	"github.com/stretchr/testify/require"
)

func TestReconcile(t *testing.T) {
	t.Chdir(t.TempDir())
	const pin = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	require.NoError(t, os.WriteFile("setup.toml", []byte("schema-version=1\n[setup]\nname='demo'\n[source]\nsha256='"+pin+"'"), 0600))
	require.NoError(t, os.WriteFile("artifact", []byte("abc"), 0600))
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"status"}, "missing"},
		{[]string{"reconcile", "--artifact", "artifact"}, "staged"},
		{[]string{"status"}, "staged"},
	} {
		cmd := rootCommand()
		var output bytes.Buffer
		cmd.SetOut(&output)
		cmd.SetArgs(tc.args)
		require.NoError(t, cmd.Execute())
		require.Equal(t, tc.want+" "+pin+"\n", output.String())
	}
}

func TestUpdateStatusShowsCandidateAuthorization(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("setup.toml", []byte("schema-version=1\n[setup]\nname='demo'\n[update]\npolicy='prompt'\n"), 0600))
	candidate := release.Candidate{Version: 1, Provider: "github-release", Release: "v1.2.3", ObservedAt: time.Now().UTC()}
	require.NoError(t, release.SaveCandidate("setup.toml", candidate))

	cmd := rootCommand()
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetArgs([]string{"update", "status"})
	require.NoError(t, cmd.Execute())
	require.Contains(t, output.String(), "release=v1.2.3")
	require.Contains(t, output.String(), "authorization=none")
}

func TestReconcileUsesConfiguredSourceURL(t *testing.T) {
	t.Chdir(t.TempDir())
	const pin = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("abc")) }))
	defer server.Close()
	require.NoError(t, os.WriteFile("setup.toml", []byte("schema-version=1\n[source]\nsha256='"+pin+"'\nurl='"+server.URL+"/artifact'\n[setup]\nname='demo'"), 0600))

	cmd := rootCommand()
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetArgs([]string{"reconcile"})
	require.NoError(t, cmd.Execute())
	require.Equal(t, "staged "+pin+"\n", output.String())
}

func TestReconcileDiscoverPersistsReleaseCandidate(t *testing.T) {
	t.Chdir(t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v1.2.3","assets":{"links":[{"name":"app.zip"}]}}`))
	}))
	defer server.Close()
	require.NoError(t, os.WriteFile("setup.toml", []byte("schema-version=1\n[source]\nprovider='gitlab-release'\nrepository='group/project'\nasset='app.zip'\nendpoint='"+server.URL+"'\ntoken='secret:GITLAB_TOKEN'\nsha256='"+strings.Repeat("a", 64)+"'\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, setupstore.SecretSet("setup.toml", "GITLAB_TOKEN", "test-token"))

	cmd := rootCommand()
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetArgs([]string{"reconcile", "--discover"})
	require.NoError(t, cmd.Execute())
	require.Contains(t, output.String(), "discovered status=new ")
	candidate, err := release.LoadCandidate("setup.toml")
	require.NoError(t, err)
	require.Equal(t, "v1.2.3", candidate.Release)

	output.Reset()
	cmd = rootCommand()
	cmd.SetOut(&output)
	cmd.SetArgs([]string{"reconcile", "--discover"})
	require.NoError(t, cmd.Execute())
	require.Contains(t, output.String(), "discovered status=unchanged ")
}

func TestReconcileDiscoverWatchStopsOnContextCancellation(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v1.2.3","assets":{"links":[{"name":"app.zip"}]}}`))
		time.AfterFunc(20*time.Millisecond, cancel)
	}))
	defer server.Close()
	require.NoError(t, os.WriteFile("setup.toml", []byte("schema-version=1\n[source]\nprovider='gitlab-release'\nrepository='group/project'\nasset='app.zip'\nendpoint='"+server.URL+"'\ntoken='secret:GITLAB_TOKEN'\nsha256='"+strings.Repeat("a", 64)+"'\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, setupstore.SecretSet("setup.toml", "GITLAB_TOKEN", "test-token"))

	cmd := rootCommand()
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetContext(ctx)
	cmd.SetArgs([]string{"reconcile", "--discover", "--watch", "--interval", "1s"})
	require.NoError(t, cmd.Execute())
	require.Contains(t, output.String(), "discovered status=new ")
}

func TestReconcileWatchStopsOnContextCancellation(t *testing.T) {
	t.Chdir(t.TempDir())
	const pin = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	ctx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("abc"))
		time.AfterFunc(20*time.Millisecond, cancel)
	}))
	defer server.Close()
	require.NoError(t, os.WriteFile("setup.toml", []byte("schema-version=1\n[source]\nsha256='"+pin+"'\nurl='"+server.URL+"/artifact'\n[setup]\nname='demo'"), 0600))

	cmd := rootCommand()
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetContext(ctx)
	cmd.SetArgs([]string{"reconcile", "--watch", "--interval", "1s"})
	require.NoError(t, cmd.Execute())
	require.Equal(t, "staged "+pin+"\n", output.String())
}

func TestValidate(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile("../../" + path)
		require.NoError(t, err)
		return string(b)
	}
	app := read("examples/deploy-agent.toml")
	setup := read("examples/setup.toml")
	_, example, ok := strings.Cut(read("docs/configuration.md"), "```toml")
	require.True(t, ok)
	python, _, ok := strings.Cut(example, "```")
	require.True(t, ok)
	for _, tc := range []struct{ name, manifest, local, want string }{
		{"generic", app, setup, ""},
		{"python", python, setup, ""},
		{"version", strings.Replace(app, "= 1", "= 2", 1), setup, "schema-version"},
		{"unknown", app + "secret = \"SENSITIVE\"\n", setup, "manifest:"},
		{"malformed", app, setup + "token = SENSITIVE", "setup:"},
		{"empty command", strings.Replace(app, "\"demo-server\"", "", 1), setup, "process.web.command"},
		{"external health", strings.Replace(python, "/health", "https://example.org", 1), setup, "health.path"},
		{"retention", app, strings.Replace(setup, "= 3", "= 0", 1), "retain-releases"},
		{"swapped", setup, app, "manifest:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			require.NoError(t, os.WriteFile("deploy-agent.toml", []byte(tc.manifest), 0600))
			require.NoError(t, os.WriteFile("setup.toml", []byte(tc.local), 0600))
			cmd := rootCommand()
			var output bytes.Buffer
			cmd.SetOut(&output)
			cmd.SetErr(&output)
			cmd.SetArgs([]string{"validate"})
			err := cmd.Execute()
			require.NotContains(t, output.String(), "SENSITIVE")
			if tc.want == "" {
				require.NoError(t, err)
				require.Contains(t, output.String(), "are valid")
				return
			}
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestSetupStatusWithoutReleasePin(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))

	status, err := setupStatus(setupPath)
	require.NoError(t, err)
	require.Equal(t, "Setup: demo\nSource: \nRelease: no release pin configured\nPrepared releases: 0\nActive release: none\nCandidate: none", status)
}

func TestDisplaySecretsDoesNotExposeValues(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, setupstore.SecretSet(setupPath, "API_TOKEN", "sensitive-value"))

	cmd := rootCommand()
	var output bytes.Buffer
	cmd.SetOut(&output)
	require.NoError(t, displaySecrets(cmd, adminservice.New(setupPath)))
	require.Equal(t, "API_TOKEN\n", output.String())
	require.NotContains(t, output.String(), "sensitive-value")
}

func TestSetupValuesAndSecrets(t *testing.T) {
	t.Chdir(t.TempDir())
	setup := "schema-version=1\n[setup]\nname='demo'\n"
	require.NoError(t, os.WriteFile("setup.toml", []byte(setup), 0600))

	cmd := rootCommand()
	cmd.SetArgs([]string{"env", "set", "PUBLIC_URL", "https://example.test"})
	require.NoError(t, cmd.Execute())

	cmd = rootCommand()
	cmd.SetArgs([]string{"secret", "set", "API_TOKEN"})
	cmd.SetIn(strings.NewReader("not-for-output\n"))
	require.NoError(t, cmd.Execute())

	var output bytes.Buffer
	cmd = rootCommand()
	cmd.SetOut(&output)
	cmd.SetArgs([]string{"env", "list"})
	require.NoError(t, cmd.Execute())
	require.Equal(t, "PUBLIC_URL=https://example.test\n", output.String())

	output.Reset()
	cmd = rootCommand()
	cmd.SetOut(&output)
	cmd.SetArgs([]string{"secret", "list"})
	require.NoError(t, cmd.Execute())
	require.Equal(t, "API_TOKEN\n", output.String())
	require.NotContains(t, output.String(), "not-for-output")

	cmd = rootCommand()
	cmd.SetArgs([]string{"secret", "unset", "API_TOKEN"})
	require.NoError(t, cmd.Execute())
}

func TestResolveReleaseManifest(t *testing.T) {
	require.Equal(t, "deploy-agent.toml", mustResolveManifest(t, "deploy-agent.toml", "", "setup.toml", false, false))
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	releaseDir := filepath.Join(dir, ".deploy-agent", "demo", "releases", "digest")
	require.NoError(t, os.MkdirAll(releaseDir, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(releaseDir, "deploy-agent.toml"), []byte("schema-version=1\\n"), 0600))
	expected, err := filepath.EvalSymlinks(filepath.Join(releaseDir, "deploy-agent.toml"))
	require.NoError(t, err)
	require.Equal(t, expected, mustResolveManifest(t, "deploy-agent.toml", releaseDir, setup, false, false))
	require.NoError(t, release.Activate(setup, releaseDir))
	require.Equal(t, expected, mustResolveManifest(t, "deploy-agent.toml", "", setup, false, true))
	_, err = resolveReleaseManifest("deploy-agent.toml", "release", setup, true, false)
	require.ErrorContains(t, err, "mutually exclusive")
	_, err = resolveReleaseManifest("deploy-agent.toml", "", setup, false, true)
	require.NoError(t, err)
	_, err = resolveReleaseManifest("deploy-agent.toml", "release", setup, false, true)
	require.ErrorContains(t, err, "--active")
}

func TestSelectLoopbackPort(t *testing.T) {
	port, err := selectLoopbackPort()
	require.NoError(t, err)
	require.GreaterOrEqual(t, port, 1)
	require.LessOrEqual(t, port, 65535)

	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	require.NoError(t, err)
	require.NoError(t, listener.Close())
}

func mustResolveManifest(t *testing.T, manifestPath, releaseDir, setupPath string, changed, active bool) string {
	t.Helper()
	value, err := resolveReleaseManifest(manifestPath, releaseDir, setupPath, changed, active)
	require.NoError(t, err)
	return value
}
