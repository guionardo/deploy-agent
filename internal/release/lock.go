package release

import (
	"fmt"
	"os"
	"path/filepath"
)

func acquireReleaseLock(setupPath, setupName string) (*os.File, error) {
	root, err := filepath.Abs(filepath.Dir(setupPath))
	if err != nil {
		return nil, fmt.Errorf("release lock: invalid setup path: %w", err)
	}
	state := filepath.Join(root, ".deploy-agent", setupName)
	if err := os.MkdirAll(state, 0700); err != nil {
		return nil, fmt.Errorf("release lock: create setup state: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(state, "release.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("release lock: open lock: %w", err)
	}
	if err := lock(file); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("release lock: acquire lock: %w", err)
	}
	return file, nil
}
