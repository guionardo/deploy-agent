package data

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestBackupAndRestoreSQLite(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n[data]\npath='data/app.db'\nretain-backups=1\n"), 0600))
	source := filepath.Join(dir, "data", "app.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(source), 0700))
	db := openSQLite(t, source)
	_, err := db.Exec("CREATE TABLE items (value TEXT); INSERT INTO items VALUES ('before');")
	require.NoError(t, err)
	require.NoError(t, db.Close())

	backup, err := Backup(context.Background(), setupPath)
	require.NoError(t, err)
	require.FileExists(t, backup.Path)

	db = openSQLite(t, source)
	_, err = db.Exec("DELETE FROM items; INSERT INTO items VALUES ('after');")
	require.NoError(t, err)
	require.NoError(t, db.Close())

	require.ErrorContains(t, Restore(context.Background(), setupPath, backup.Path, false), "without confirmation")
	require.NoError(t, Restore(context.Background(), setupPath, backup.Path, true))
	db = openSQLite(t, source)
	var value string
	require.NoError(t, db.QueryRow("SELECT value FROM items").Scan(&value))
	require.Equal(t, "before", value)
	require.NoError(t, db.Close())
}

func TestRestoreRejectsBackupOutsideSetupBackupDirectory(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n[data]\npath='app.db'\n"), 0600))
	outside := filepath.Join(dir, "outside.sqlite")
	openSQLite(t, outside).Close()
	require.ErrorContains(t, Restore(context.Background(), setupPath, outside, true), "inside the setup backup directory")
}

func TestBackupRetentionRemovesUnreferencedSnapshots(t *testing.T) {
	dir := t.TempDir()
	setupPath := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setupPath, []byte("schema-version=1\n[setup]\nname='demo'\n[data]\npath='app.db'\nretain-backups=1\n"), 0600))
	source := filepath.Join(dir, "app.db")
	db := openSQLite(t, source)
	_, err := db.Exec("CREATE TABLE items (value TEXT);")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	first, err := Backup(context.Background(), setupPath)
	require.NoError(t, err)
	time.Sleep(time.Millisecond)
	second, err := Backup(context.Background(), setupPath)
	require.NoError(t, err)
	require.NoFileExists(t, first.Path)
	require.FileExists(t, second.Path)
}

func openSQLite(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	require.NoError(t, db.Ping())
	return db
}
