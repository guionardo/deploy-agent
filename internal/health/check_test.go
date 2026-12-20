package health

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/guionardo/deploy-agent/internal/setupstore"
	"github.com/stretchr/testify/require"
)

func TestCheckDependenciesFilesystem(t *testing.T) {
	target := t.TempDir()
	manifest := config.Manifest{Dependencies: map[string]config.DependencyCheck{
		"data": {Kind: "filesystem", Policy: "required", Access: []string{"exists", "read", "write"}, MinFreeBytes: 1},
	}}
	setup := config.Setup{Dependencies: map[string]config.DependencyTarget{
		"data": {Target: target},
	}}

	require.NoError(t, CheckDependencies(context.Background(), manifest, setup, ""))
	entries, err := os.ReadDir(target)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestCheckDependenciesAdvisoryMissingTarget(t *testing.T) {
	manifest := config.Manifest{Dependencies: map[string]config.DependencyCheck{
		"cache": {Kind: "tcp", Policy: "advisory"},
	}}
	require.NoError(t, CheckDependencies(context.Background(), manifest, config.Setup{}, ""))
}

func TestCheckDependenciesRequiredMissingTarget(t *testing.T) {
	manifest := config.Manifest{Dependencies: map[string]config.DependencyCheck{
		"database": {Kind: "tcp", Policy: "required"},
	}}
	err := CheckDependencies(context.Background(), manifest, config.Setup{}, "")
	require.EqualError(t, err, "required dependency healthcheck failed: database")
}

func TestCheckDependenciesTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	manifest := config.Manifest{Dependencies: map[string]config.DependencyCheck{
		"database": {Kind: "tcp", Policy: "required", TimeoutMS: 1000},
	}}
	setup := config.Setup{Dependencies: map[string]config.DependencyTarget{
		"database": {Target: listener.Addr().String()},
	}}
	require.NoError(t, CheckDependencies(context.Background(), manifest, setup, ""))
}

func TestCheckDependenciesFilesystemReadFailure(t *testing.T) {
	manifest := config.Manifest{Dependencies: map[string]config.DependencyCheck{
		"data": {Kind: "filesystem", Policy: "required", Access: []string{"exists"}},
	}}
	setup := config.Setup{Dependencies: map[string]config.DependencyTarget{
		"data": {Target: filepath.Join(t.TempDir(), "missing")},
	}}
	err := CheckDependencies(context.Background(), manifest, setup, "")
	require.Error(t, err)
}

func TestCheckDependenciesFilesystemMinimumFreeFailure(t *testing.T) {
	manifest := config.Manifest{Dependencies: map[string]config.DependencyCheck{
		"data": {Kind: "filesystem", Policy: "required", MinFreeBytes: ^uint64(0)},
	}}
	setup := config.Setup{Dependencies: map[string]config.DependencyTarget{
		"data": {Target: t.TempDir()},
	}}
	require.Error(t, CheckDependencies(context.Background(), manifest, setup, ""))
}

func TestProbeDatabaseSQLite(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	require.NoError(t, setupstore.SecretSet(setupPath, "DATABASE_URL", "file:deploy-agent-health?mode=memory&cache=shared"))

	require.NoError(t, probeDatabase(context.Background(), "sqlite", "secret:DATABASE_URL", setupPath))
}
