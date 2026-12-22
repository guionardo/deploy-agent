package lifecycle

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReconcileStartsAndStopsProcess(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	manifestPath := filepath.Join(dir, "release", "deploy-agent.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, os.MkdirAll(filepath.Dir(manifestPath), 0700))
	executable, err := filepath.Abs(os.Args[0])
	require.NoError(t, err)
	expectedDir, err := filepath.EvalSymlinks(filepath.Dir(manifestPath))
	require.NoError(t, err)
	manifest := "schema-version=1\n[application]\nname='demo'\n[runtime]\nprovider='generic'\n[process.web]\ncommand=['" + executable + "', '-test.run=TestLifecycleHelper']\n"
	require.NoError(t, os.WriteFile(manifestPath, []byte(manifest), 0600))

	manager, err := New(setupPath)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, manager.Reconcile(ctx, manifestPath, setupPath, []string{
		"DEPLOY_AGENT_LIFECYCLE_HELPER=1",
		"DEPLOY_AGENT_EXPECTED_DIR=" + expectedDir,
	}, ""))
	require.Equal(t, StateActive, manager.state.State)
	require.NoError(t, manager.Reconcile(ctx, manifestPath, setupPath, []string{
		"DEPLOY_AGENT_LIFECYCLE_HELPER=1",
		"DEPLOY_AGENT_EXPECTED_DIR=" + expectedDir,
		"DEPLOY_AGENT_CHANGED=1",
	}, ""))
	require.NoError(t, manager.Stop(ctx))
	require.Equal(t, StateIdle, manager.state.State)

	events, err := os.ReadFile(manager.eventPath)
	require.NoError(t, err)
	require.Contains(t, string(events), "process_active")
	require.Contains(t, string(events), "process_idle")
	require.Contains(t, string(events), "dependency_readiness_passed")
	require.Contains(t, string(events), "configuration_changed")
	require.NotContains(t, string(events), "DEPLOY_AGENT_LIFECYCLE_HELPER=1")
	for _, line := range strings.Split(strings.TrimSpace(string(events)), "\n") {
		var recorded event
		require.NoError(t, json.Unmarshal([]byte(line), &recorded))
		require.Equal(t, "demo", recorded.Setup)
		require.NotEmpty(t, recorded.Operation)
		require.NotEmpty(t, recorded.NextState)
	}
}

func TestRecordDiscoveryWritesSanitizedEvent(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))

	require.NoError(t, RecordDiscovery(context.Background(), setupPath, "changed", "candidate-id", "success"))
	manager, err := New(setupPath)
	require.NoError(t, err)
	events, err := os.ReadFile(manager.eventPath)
	require.NoError(t, err)
	require.Contains(t, string(events), `"type":"release_discovery_changed"`)
	require.Contains(t, string(events), `"revision":"candidate-id"`)
	require.NotContains(t, string(events), "token")
}

func TestLifecycleHelper(t *testing.T) {
	if os.Getenv("DEPLOY_AGENT_LIFECYCLE_HELPER") != "1" {
		return
	}
	expected := os.Getenv("DEPLOY_AGENT_EXPECTED_DIR")
	if expected != "" {
		actual, err := os.Getwd()
		if err != nil || actual != expected {
			os.Exit(2)
		}
	}
	for {
		time.Sleep(time.Second)
	}
}

func TestMonitorStopsAfterRestartBudget(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	manifestPath := filepath.Join(dir, "deploy-agent.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	executable, err := filepath.Abs(os.Args[0])
	require.NoError(t, err)
	manifest := "schema-version=1\n[application]\nname='demo'\n[runtime]\nprovider='generic'\n[process.web]\ncommand=['" + executable + "', '-test.run=TestLifecycleExitHelper']\n"
	require.NoError(t, os.WriteFile(manifestPath, []byte(manifest), 0600))

	manager, err := New(setupPath)
	require.NoError(t, err)
	err = manager.Monitor(context.Background(), manifestPath, setupPath, []string{"DEPLOY_AGENT_EXIT_HELPER=1"}, "", RestartPolicy{MaxAttempts: 2})
	require.ErrorContains(t, err, "restart policy exhausted")
	events, err := os.ReadFile(manager.eventPath)
	require.NoError(t, err)
	require.Equal(t, 3, strings.Count(string(events), "process_crashed"))
}

func TestLifecycleExitHelper(t *testing.T) {
	if os.Getenv("DEPLOY_AGENT_EXIT_HELPER") != "1" {
		return
	}
}
