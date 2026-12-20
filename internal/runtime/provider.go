// Package runtime resolves the runtime-specific process boundary.
package runtime

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
)

// Command validates and returns the executable command for a manifest.
func Command(manifest config.Manifest) ([]string, error) {
	if len(manifest.Command) == 0 {
		return nil, errors.New("runtime: command is empty")
	}
	switch manifest.Provider {
	case "generic":
		return append([]string{}, manifest.Command...), nil
	case "python-uv":
		if manifest.Command[0] == "uv" {
			return append([]string{}, manifest.Command...), nil
		}
		command := []string{"uv", "run"}
		return append(command, manifest.Command...), nil
	default:
		return nil, errors.New("runtime: unsupported provider")
	}
}


// Validate checks that the resolved executable is available before process start.
func Validate(command []string) error {
	if len(command) == 0 || strings.TrimSpace(command[0]) == "" {
		return errors.New("runtime: executable is empty")
	}
	if _, err := exec.LookPath(command[0]); err != nil {
		return fmt.Errorf("runtime: executable %q is unavailable", command[0])
	}
	return nil
}
