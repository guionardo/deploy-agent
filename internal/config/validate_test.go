package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestLoadSetupUpdatePolicyAndWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.toml")
	setup := "schema-version=1\n[setup]\nname='demo'\n[update]\npolicy='prompt'\n[update.window]\ntimezone='America/Sao_Paulo'\ndays=['sunday']\nstart='02:00'\nend='04:00'\n"
	require.NoError(t, os.WriteFile(path, []byte(setup), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, "prompt", loaded.Update.Mode)
	require.Equal(t, &UpdateWindow{Timezone: "America/Sao_Paulo", Days: []string{"sunday"}, Start: "02:00", End: "04:00"}, loaded.Update.Window)
}

func TestLoadSetupUpdatePolicyDefaultsToManual(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, "manual", loaded.Update.Mode)
}

func TestLoadSetupDataRecoveryDefaultsAndValidates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n[data]\npath='data/app.db'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, DataConfig{Kind: "sqlite", Path: "data/app.db", RetainBackups: 3}, loaded.Data)
}

func TestLoadSetupCollectorConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.toml")
	setup := "schema-version=1\n[setup]\nname='demo'\n[observability]\ninject-endpoint=true\n[observability.collector]\ncommand=['otelcol','--config','collector.yaml']\nsha256='" + strings.Repeat("a", 64) + "'\nendpoint='http://127.0.0.1:4318'\nreadiness='http://127.0.0.1:13133/'\nmax-restarts=4\nbackoff-ms=250\n"
	require.NoError(t, os.WriteFile(path, []byte(setup), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, &CollectorConfig{
		Command:     []string{"otelcol", "--config", "collector.yaml"},
		SHA256:      strings.Repeat("a", 64),
		Endpoint:    "http://127.0.0.1:4318",
		Readiness:   "http://127.0.0.1:13133/",
		MaxRestarts: 4,
		Backoff:     250 * time.Millisecond,
	}, loaded.Observability.Collector)
}

func TestLoadSetupCollectorRejectsRemoteEndpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.toml")
	setup := "schema-version=1\n[setup]\nname='demo'\n[observability.collector]\ncommand=['otelcol']\nsha256='" + strings.Repeat("a", 64) + "'\nendpoint='https://collector.example.test'\nreadiness='http://127.0.0.1:13133/'\n"
	require.NoError(t, os.WriteFile(path, []byte(setup), 0600))

	_, err := LoadSetupConfig(path)
	require.ErrorContains(t, err, "collector.endpoint must be an HTTP loopback URL")
}

func TestLoadSetupConsoleCollectorConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.toml")
	setup := "schema-version=1\n[setup]\nname='demo'\n[observability.console-collector]\ncommand=['otelcol','--config','console.yaml']\nsha256='" + strings.Repeat("b", 64) + "'\nendpoint='http://127.0.0.1:4319'\nreadiness='http://127.0.0.1:13134/'\n"
	require.NoError(t, os.WriteFile(path, []byte(setup), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, &CollectorConfig{
		Command:     []string{"otelcol", "--config", "console.yaml"},
		SHA256:      strings.Repeat("b", 64),
		Endpoint:    "http://127.0.0.1:4319",
		Readiness:   "http://127.0.0.1:13134/",
		MaxRestarts: 2,
		Backoff:     100 * time.Millisecond,
	}, loaded.Observability.ConsoleCollector)
}

func TestLoadSetupRejectsAbsoluteDataPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n[data]\npath='/var/lib/app.db'\n"), 0600))

	_, err := LoadSetupConfig(path)
	require.ErrorContains(t, err, "data.path must be a non-empty relative local path")
}

func TestLoadSetupAutomaticPolicyRequiresValidWindow(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"missing window", "[update]\npolicy='automatic'\n", "update.window is required"},
		{"invalid timezone", "[update]\npolicy='automatic'\n[update.window]\ntimezone='Mars/Olympus'\ndays=['sunday']\nstart='02:00'\nend='04:00'\n", "valid IANA timezone"},
		{"invalid day", "[update]\npolicy='automatic'\n[update.window]\ntimezone='UTC'\ndays=['funday']\nstart='02:00'\nend='04:00'\n", "unique weekday"},
		{"invalid time", "[update]\npolicy='automatic'\n[update.window]\ntimezone='UTC'\ndays=['sunday']\nstart='25:00'\nend='04:00'\n", "use HH:MM"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "setup.toml")
			require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n"+tc.body), 0600))
			_, err := LoadSetupConfig(path)
			require.ErrorContains(t, err, tc.want)
		})
	}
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

func TestLoadManifestDependencyChecks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deploy-agent.toml")
	manifest := `schema-version = 1
[application]
name = "demo"
[runtime]
provider = "generic"
[process.web]
command = ["demo"]
[dependencies.database]
kind = "tcp"
policy = "advisory"
timeout-ms = 250
[dependencies.data]
kind = "filesystem"
access = ["exists", "read", "write"]
min-free-bytes = 1
`
	require.NoError(t, os.WriteFile(path, []byte(manifest), 0600))

	loaded, err := LoadManifest(path)
	require.NoError(t, err)
	require.Equal(t, DependencyCheck{Kind: "tcp", Policy: "advisory", TimeoutMS: 250}, loaded.Dependencies["database"])
	require.Equal(t, DependencyCheck{Kind: "filesystem", Policy: "required", TimeoutMS: 1000, Access: []string{"exists", "read", "write"}, MinFreeBytes: 1}, loaded.Dependencies["data"])
}

func TestValidateRequiresDependencyTarget(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "deploy-agent.toml")
	setupPath := filepath.Join(dir, "setup.toml")
	manifest := `schema-version = 1
[application]
name = "demo"
[runtime]
provider = "generic"
[process.web]
command = ["demo"]
[dependencies.database]
kind = "tcp"
`
	setup := `schema-version = 1
[setup]
name = "demo"
`
	require.NoError(t, os.WriteFile(manifestPath, []byte(manifest), 0600))
	require.NoError(t, os.WriteFile(setupPath, []byte(setup), 0600))
	require.ErrorContains(t, Validate(manifestPath, setupPath), "requires a target")
}

func TestLoadManifestDatabaseRequiresSupportedEngine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deploy-agent.toml")
	manifest := `schema-version = 1
[application]
name = "demo"
[runtime]
provider = "generic"
[process.web]
command = ["demo"]
[dependencies.database]
kind = "database"
engine = "mssql"
`
	require.NoError(t, os.WriteFile(path, []byte(manifest), 0600))

	_, err := LoadManifest(path)
	require.ErrorContains(t, err, "engine must be postgres, mysql, sqlite, or oracle")
}

func TestValidateDatabaseRequiresConnectionReference(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "deploy-agent.toml")
	setupPath := filepath.Join(dir, "setup.toml")
	manifest := `schema-version = 1
[application]
name = "demo"
[runtime]
provider = "generic"
[process.web]
command = ["demo"]
[dependencies.database]
kind = "database"
engine = "postgres"
`
	setup := `schema-version = 1
[setup]
name = "demo"
`
	require.NoError(t, os.WriteFile(manifestPath, []byte(manifest), 0600))
	require.NoError(t, os.WriteFile(setupPath, []byte(setup), 0600))
	require.ErrorContains(t, Validate(manifestPath, setupPath), "requires a connection reference")
}

func TestLoadSetupObservabilityEndpoint(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n[observability]\nendpoint='http://127.0.0.1:4318/v1/logs'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, "http://127.0.0.1:4318/v1/logs", loaded.Observability.Endpoint)
}

func TestLoadSetupLocalOTLPConsoleEndpoint(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n[observability]\ninject-endpoint=true\n[observability.otlp]\nmode='console'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, &OTLPConfig{Sinks: []string{"console"}, MaxBodyBytes: 1 << 20}, loaded.Observability.OTLP)
}

func TestLoadSetupResourceMetricsDefaultsAndRequiresOTLP(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n[observability.resources]\nenabled=true\n[observability.otlp]\nmode='console'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, &ResourceMetricsConfig{Enabled: true, Interval: 10 * time.Second}, loaded.Observability.Resources)

	withoutOTLP := filepath.Join(dir, "without-otlp.toml")
	require.NoError(t, os.WriteFile(withoutOTLP, []byte("schema-version=1\n[setup]\nname='demo'\n[observability.resources]\nenabled=true\n"), 0600))
	_, err = LoadSetupConfig(withoutOTLP)
	require.ErrorContains(t, err, "requires observability.otlp")
}

func TestLoadSetupResourceMetricsRejectsShortInterval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n[observability.resources]\nenabled=true\ninterval-ms=99\n[observability.otlp]\nmode='console'\n"), 0600))

	_, err := LoadSetupConfig(path)
	require.ErrorContains(t, err, "interval-ms must be at least 100")
}

func TestLoadSetupLocalOTLPFanout(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n[observability.otlp]\nsinks=['console','external']\nendpoint='https://collector.example'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, []string{"console", "external"}, loaded.Observability.OTLP.Sinks)
	require.Equal(t, "https://collector.example", loaded.Observability.OTLP.Endpoint)
}

func TestLoadSetupLocalOTLPRejectsDuplicateSinks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n[observability.otlp]\nsinks=['console','console']\n"), 0600))

	_, err := LoadSetupConfig(path)
	require.ErrorContains(t, err, "cannot contain duplicates")
}

func TestLoadSetupLocalOTLPExternalEndpointRejectsRemoteHTTP(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n[observability.otlp]\nmode='external'\nendpoint='http://collector.example'\n"), 0600))

	_, err := LoadSetupConfig(path)
	require.ErrorContains(t, err, "must use HTTPS")
}

func TestLoadSetupObservabilityRejectsRemoteHTTP(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[setup]\nname='demo'\n[observability]\nendpoint='http://collector.example/v1/logs'\n"), 0600))

	_, err := LoadSetupConfig(path)
	require.ErrorContains(t, err, "must use HTTPS")
}

func TestLoadSetupSourceURL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[source]\nsha256='"+strings.Repeat("a", 64)+"'\nurl='https://releases.example.test/app.zip'\n[setup]\nname='demo'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, "https://releases.example.test/app.zip", loaded.SourceURL)
}

func TestLoadSetupSourceURLRejectsRemoteHTTP(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[source]\nsha256='"+strings.Repeat("a", 64)+"'\nurl='http://releases.example.test/app.zip'\n[setup]\nname='demo'\n"), 0600))

	_, err := LoadSetupConfig(path)
	require.ErrorContains(t, err, "must use HTTPS")
}

func TestLoadSetupGitHubReleaseSource(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[source]\nprovider='github-release'\nrepository='owner/repo'\nasset='app.zip'\nsha256='"+strings.Repeat("a", 64)+"'\n[setup]\nname='demo'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, "github-release", loaded.SourceProvider)
	require.Equal(t, "owner/repo", loaded.SourceRepo)
	require.Equal(t, "latest", loaded.SourceRelease)
	require.Equal(t, "app.zip", loaded.SourceAsset)
}

func TestLoadSetupGitHubReleaseTokenReference(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[source]\nprovider='github-release'\nrepository='owner/repo'\nasset='app.zip'\ntoken='secret:GITHUB_TOKEN'\nsha256='"+strings.Repeat("a", 64)+"'\n[setup]\nname='demo'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, "GITHUB_TOKEN", loaded.SourceTokenRef)
}

func TestLoadSetupGitLabReleaseSource(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[source]\nprovider='gitlab-release'\nrepository='group/project'\nasset='app.zip'\nsha256='"+strings.Repeat("a", 64)+"'\n[setup]\nname='demo'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, "gitlab-release", loaded.SourceProvider)
	require.Equal(t, "group/project", loaded.SourceRepo)
}

func TestLoadSetupGiteaReleaseEndpoint(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(path, []byte("schema-version=1\n[source]\nprovider='gitea-release'\nrepository='owner/repo'\nendpoint='https://gitea.example.test'\nasset='app.zip'\nsha256='"+strings.Repeat("a", 64)+"'\n[setup]\nname='demo'\n"), 0600))

	loaded, err := LoadSetupConfig(path)
	require.NoError(t, err)
	require.Equal(t, "gitea-release", loaded.SourceProvider)
	require.Equal(t, "https://gitea.example.test", loaded.SourceEndpoint)
}
