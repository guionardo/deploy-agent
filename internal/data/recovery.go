// Package data manages setup-local persistent-data backups.
package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/guionardo/deploy-agent/internal/lifecycle"
	_ "modernc.org/sqlite"
)

type BackupRecord struct {
	Path      string    `json:"path"`
	CreatedAt time.Time `json:"created_at"`
	Kind      string    `json:"kind"`
}

type recoveryRecord struct {
	Backup   string    `json:"backup"`
	Target   string    `json:"target"`
	Outcome  string    `json:"outcome"`
	Recorded time.Time `json:"recorded_at"`
}

// Backup creates a consistent SQLite snapshot and applies configured retention.
func Backup(ctx context.Context, setupPath string) (BackupRecord, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return BackupRecord{}, err
	}
	if setup.Data.Kind != "sqlite" {
		return BackupRecord{}, errors.New("data: setup.data.path must configure sqlite recovery")
	}
	source, err := dataPath(setupPath, setup.Data.Path)
	if err != nil {
		return BackupRecord{}, err
	}
	if _, err := os.Stat(source); err != nil {
		return BackupRecord{}, fmt.Errorf("data: source database: %w", err)
	}
	root, err := backupRoot(setupPath, setup.Name)
	if err != nil {
		return BackupRecord{}, err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return BackupRecord{}, fmt.Errorf("data: create backup directory: %w", err)
	}
	now := time.Now().UTC()
	name := now.Format("20060102T150405.000000000Z") + ".sqlite"
	target := filepath.Join(root, name)
	tmp, err := os.CreateTemp(root, ".backup-*.sqlite")
	if err != nil {
		return BackupRecord{}, fmt.Errorf("data: create temporary backup: %w", err)
	}
	tmpName := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return BackupRecord{}, fmt.Errorf("data: close temporary backup: %w", err)
	}
	defer os.Remove(tmpName)
	if err := vacuumInto(ctx, source, tmpName); err != nil {
		_ = recordEvent(ctx, setupPath, "data_backup", name, "failure")
		return BackupRecord{}, err
	}
	if err := replaceFile(tmpName, target); err != nil {
		_ = recordEvent(ctx, setupPath, "data_backup", name, "failure")
		return BackupRecord{}, fmt.Errorf("data: publish backup: %w", err)
	}
	record := BackupRecord{Path: target, CreatedAt: now, Kind: setup.Data.Kind}
	if err := writeJSON(target+".json", record); err != nil {
		return BackupRecord{}, err
	}
	if err := cleanup(root, setup.Data.RetainBackups); err != nil {
		return BackupRecord{}, err
	}
	if err := recordEvent(ctx, setupPath, "data_backup", name, "success"); err != nil {
		return BackupRecord{}, err
	}
	return record, nil
}

// Restore validates a backup and atomically replaces the configured database.
// Existing data is never replaced without explicit confirmation.
func Restore(ctx context.Context, setupPath, backupPath string, confirm bool) error {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return err
	}
	if setup.Data.Kind != "sqlite" {
		return errors.New("data: setup.data.path must configure sqlite recovery")
	}
	target, err := dataPath(setupPath, setup.Data.Path)
	if err != nil {
		return err
	}
	backup, err := filepath.Abs(backupPath)
	if err != nil {
		return errors.New("data: invalid backup path")
	}
	root, err := backupRoot(setupPath, setup.Name)
	if err != nil {
		return err
	}
	inside, err := filepath.Rel(root, backup)
	if err != nil || filepath.IsAbs(inside) || inside == "." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) || inside == ".." {
		return errors.New("data: backup must be inside the setup backup directory")
	}
	if filepath.Ext(backup) != ".sqlite" {
		return errors.New("data: backup must be a SQLite snapshot")
	}
	backupInfo, err := os.Lstat(backup)
	if err != nil {
		return fmt.Errorf("data: backup: %w", err)
	}
	if !backupInfo.Mode().IsRegular() {
		return errors.New("data: backup must be a regular file")
	}
	targetInfo, err := os.Lstat(target)
	if err == nil && targetInfo.Mode()&os.ModeSymlink != 0 {
		return errors.New("data: refusing to replace a symlink target")
	}
	if err == nil && !confirm {
		return errors.New("data: refusing to replace existing database without confirmation")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("data: inspect target: %w", err)
	}
	if err := integrityCheck(ctx, backup); err != nil {
		_ = appendRecoveryRecord(root, recoveryRecord{Backup: backup, Target: target, Outcome: "failure", Recorded: time.Now().UTC()})
		_ = recordEvent(ctx, setupPath, "data_restore", filepath.Base(backup), "failure")
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return fmt.Errorf("data: create target directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".restore-*")
	if err != nil {
		return fmt.Errorf("data: create restore temporary file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := copyFile(tmp, backup); err != nil {
		_ = tmp.Close()
		_ = appendRecoveryRecord(root, recoveryRecord{Backup: backup, Target: target, Outcome: "failure", Recorded: time.Now().UTC()})
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("data: sync restored database: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("data: close restored database: %w", err)
	}
	if err := os.Chmod(tmpName, 0600); err != nil {
		return fmt.Errorf("data: protect restored database: %w", err)
	}
	if err := replaceFile(tmpName, target); err != nil {
		_ = appendRecoveryRecord(root, recoveryRecord{Backup: backup, Target: target, Outcome: "failure", Recorded: time.Now().UTC()})
		return fmt.Errorf("data: activate restored database: %w", err)
	}
	if err := appendRecoveryRecord(root, recoveryRecord{Backup: backup, Target: target, Outcome: "success", Recorded: time.Now().UTC()}); err != nil {
		return err
	}
	return recordEvent(ctx, setupPath, "data_restore", filepath.Base(backup), "success")
}

func vacuumInto(ctx context.Context, source, target string) error {
	db, err := sql.Open("sqlite", "file:"+source+"?mode=ro")
	if err != nil {
		return fmt.Errorf("data: open SQLite source: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", target); err != nil {
		return fmt.Errorf("data: create consistent SQLite backup: %w", err)
	}
	return nil
}

func integrityCheck(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return fmt.Errorf("data: open SQLite backup: %w", err)
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("data: check SQLite backup: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("data: SQLite integrity check failed: %s", result)
	}
	return nil
}

func copyFile(dst *os.File, source string) error {
	src, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("data: open backup: %w", err)
	}
	defer src.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("data: copy backup: %w", err)
	}
	return nil
}

func dataPath(setupPath, configured string) (string, error) {
	base, err := filepath.Abs(filepath.Dir(setupPath))
	if err != nil {
		return "", errors.New("data: invalid configured database path")
	}
	path, err := filepath.Abs(filepath.Join(base, configured))
	if err != nil {
		return "", errors.New("data: invalid configured database path")
	}
	relative, err := filepath.Rel(filepath.Join(base, ".deploy-agent"), path)
	if err != nil || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
		return "", errors.New("data: database path must remain outside the deploy-agent state directory")
	}
	return path, nil
}

func replaceFile(source, target string) error {
	// shortcut: Windows has no portable atomic replace in os.Rename; preserve the old file and restore it if activation fails.
	if err := os.Rename(source, target); err == nil {
		return nil
	} else if _, statErr := os.Lstat(target); statErr != nil {
		return err
	}
	previous, err := os.CreateTemp(filepath.Dir(target), ".previous-*")
	if err != nil {
		return fmt.Errorf("data: preserve current database: %w", err)
	}
	previousName := previous.Name()
	if err := previous.Close(); err != nil {
		_ = os.Remove(previousName)
		return fmt.Errorf("data: close preserved database: %w", err)
	}
	_ = os.Remove(previousName)
	if err := os.Rename(target, previousName); err != nil {
		return fmt.Errorf("data: preserve current database: %w", err)
	}
	if err := os.Rename(source, target); err != nil {
		_ = os.Rename(previousName, target)
		return fmt.Errorf("data: activate restored database: %w", err)
	}
	_ = os.Remove(previousName)
	return nil
}

func backupRoot(setupPath, name string) (string, error) {
	root, err := filepath.Abs(filepath.Join(filepath.Dir(setupPath), ".deploy-agent", name, "data-backups"))
	if err != nil {
		return "", errors.New("data: invalid setup path")
	}
	return root, nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".metadata-*")
	if err != nil {
		return fmt.Errorf("data: create metadata: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("data: protect metadata: %w", err)
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("data: write metadata: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("data: close metadata: %w", err)
	}
	return os.Rename(name, path)
}

func appendRecoveryRecord(root string, value recoveryRecord) error {
	file, err := os.OpenFile(filepath.Join(root, "recovery.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("data: open recovery record: %w", err)
	}
	defer file.Close()
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = file.Write(append(data, '\n'))
	return err
}

func cleanup(root string, retain int) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	protected := make(map[string]bool)
	if file, err := os.Open(filepath.Join(root, "recovery.jsonl")); err == nil {
		defer file.Close()
		decoder := json.NewDecoder(file)
		for {
			var record recoveryRecord
			if err := decoder.Decode(&record); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return fmt.Errorf("data: read recovery records: %w", err)
			}
			protected[record.Backup] = true
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var backups []os.DirEntry
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".sqlite" {
			backups = append(backups, entry)
		}
	}
	sort.Slice(backups, func(i, j int) bool { return backups[i].Name() > backups[j].Name() })
	kept := 0
	for _, entry := range backups {
		path := filepath.Join(root, entry.Name())
		if protected[path] {
			continue
		}
		if kept < retain {
			kept++
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("data: remove old backup: %w", err)
		}
		_ = os.Remove(path + ".json")
	}
	return nil
}

func recordEvent(ctx context.Context, setupPath, kind, revision, outcome string) error {
	return lifecycle.RecordAdministrative(ctx, setupPath, kind, revision, outcome)
}
