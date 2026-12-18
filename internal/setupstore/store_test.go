package setupstore

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStoresAreScopedBySetupName(t *testing.T) {
	dir := t.TempDir()
	setup := func(name string) string {
		path := filepath.Join(dir, name+".toml")
		contents := "schema-version=1\n[setup]\nname='" + name + "'\n"
		require.NoError(t, os.WriteFile(path, []byte(contents), 0600))
		return path
	}
	first, second := setup("first"), setup("second")

	require.NoError(t, EnvSet(first, "MODE", "first"))
	require.NoError(t, EnvSet(second, "MODE", "second"))
	require.NoError(t, SecretSet(first, "TOKEN", "first-secret"))
	require.NoError(t, SecretSet(second, "TOKEN", "second-secret"))

	firstEnv, err := EnvList(first)
	require.NoError(t, err)
	secondEnv, err := EnvList(second)
	require.NoError(t, err)
	require.Equal(t, "first", firstEnv["MODE"])
	require.Equal(t, "second", secondEnv["MODE"])

	_, firstVault, err := Paths(first)
	require.NoError(t, err)
	vaultBytes, err := os.ReadFile(firstVault)
	require.NoError(t, err)
	require.NotContains(t, string(vaultBytes), "first-secret")

	firstNames, err := SecretList(first)
	require.NoError(t, err)
	secondNames, err := SecretList(second)
	require.NoError(t, err)
	require.Equal(t, []string{"TOKEN"}, firstNames)
	require.Equal(t, []string{"TOKEN"}, secondNames)
}
