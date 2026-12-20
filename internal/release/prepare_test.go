package release

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPrepareExtractsVerifiedArchive(t *testing.T) {
	dir := t.TempDir()
	archive := []zipEntry{
		{name: "deploy-agent.toml", data: "schema-version=1\n", mode: 0600},
		{name: "app/main.py", data: "print('ok')", mode: 0600},
		{name: "app/bin/run", data: "#!/bin/sh", mode: 0700},
	}
	setup, pin := writePreparedFixture(t, dir, archive)
	destination, err := Prepare(setup)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, ".deploy-agent", "demo", "releases", pin), destination)

	data, err := os.ReadFile(filepath.Join(destination, "app", "main.py"))
	require.NoError(t, err)
	require.Equal(t, "print('ok')", string(data))
	info, err := os.Stat(filepath.Join(destination, "app", "bin", "run"))
	require.NoError(t, err)
	require.True(t, info.Mode().IsRegular())

	retry, err := Prepare(setup)
	require.NoError(t, err)
	require.Equal(t, destination, retry)
}

func TestPrepareRejectsUnsafeArchiveEntry(t *testing.T) {
	for _, name := range []string{"../outside", "/absolute", "dir\\\\outside", "app/../outside"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			setup, _ := writePreparedFixture(t, dir, []zipEntry{{name: name, data: "blocked", mode: 0600}})
			_, err := Prepare(setup)
			require.ErrorContains(t, err, "unsafe path")
			require.NoFileExists(t, filepath.Join(dir, "outside"))
		})
	}
}

func TestPrepareRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	setup, _ := writePreparedFixture(t, dir, []zipEntry{{name: "link", data: "target", mode: os.ModeSymlink}})
	_, err := Prepare(setup)
	require.ErrorContains(t, err, "unsupported entry")
}

func TestPrepareAppliesReleaseRetention(t *testing.T) {
	dir := t.TempDir()
	setup, _ := writePreparedFixture(t, dir, []zipEntry{{name: "deploy-agent.toml", data: "schema-version=1\n", mode: 0600}})
	setupData, err := os.ReadFile(setup)
	require.NoError(t, err)
	setupData = append(setupData, []byte("\n[update]\nretain-releases=1\n")...)
	require.NoError(t, os.WriteFile(setup, setupData, 0600))

	setupRoot := filepath.Join(dir, ".deploy-agent", "demo")
	releases := filepath.Join(setupRoot, "releases")
	require.NoError(t, os.MkdirAll(filepath.Join(releases, "active"), 0700))
	require.NoError(t, os.MkdirAll(filepath.Join(releases, "old"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(setupRoot, "active"), []byte("active\n"), 0600))

	destination, err := Prepare(setup)
	require.NoError(t, err)
	require.DirExists(t, destination)
	require.DirExists(t, filepath.Join(releases, "active"))
	require.NoDirExists(t, filepath.Join(releases, "old"))
}

func TestPrepareRejectsUnsafeActivePointerDuringRetention(t *testing.T) {
	dir := t.TempDir()
	setup, _ := writePreparedFixture(t, dir, []zipEntry{{name: "deploy-agent.toml", data: "schema-version=1\n", mode: 0600}})
	setupData, err := os.ReadFile(setup)
	require.NoError(t, err)
	setupData = append(setupData, []byte("\n[update]\nretain-releases=1\n")...)
	require.NoError(t, os.WriteFile(setup, setupData, 0600))

	setupRoot := filepath.Join(dir, ".deploy-agent", "demo")
	releases := filepath.Join(setupRoot, "releases")
	require.NoError(t, os.MkdirAll(filepath.Join(releases, "old"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(setupRoot, "active"), []byte("../old\n"), 0600))

	_, err = Prepare(setup)
	require.ErrorContains(t, err, "invalid active pointer")
	require.DirExists(t, filepath.Join(releases, "old"))
}

type zipEntry struct {
	name string
	data string
	mode os.FileMode
}

func writePreparedFixture(t *testing.T, dir string, entries []zipEntry) (string, string) {
	t.Helper()
	setup := filepath.Join(dir, "setup.toml")

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		header.SetMode(entry.mode)
		file, err := writer.CreateHeader(header)
		require.NoError(t, err)
		_, err = io.WriteString(file, entry.data)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())

	archiveData := buffer.Bytes()
	sum := sha256.Sum256(archiveData)
	pin := fmt.Sprintf("%x", sum)
	cache := filepath.Join(dir, ".deploy-agent")
	require.NoError(t, os.MkdirAll(cache, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(cache, pin), archiveData, 0600))
	require.NoError(t, os.WriteFile(setup, []byte(fmt.Sprintf("schema-version=1\n[setup]\nname='demo'\n[source]\nsha256='%s'\n", pin)), 0600))
	return setup, pin
}
