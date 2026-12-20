package health

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sort"
	"time"

	"github.com/guionardo/deploy-agent/internal/config"
)

// CheckDependencies runs the manifest's opt-in dependency probes before activation.
// Targets come from setup so a release cannot redirect a probe to an arbitrary host or path.
func CheckDependencies(ctx context.Context, manifest config.Manifest, setup config.Setup) error {
	names := make([]string, 0, len(manifest.Dependencies))
	for name := range manifest.Dependencies {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		check := manifest.Dependencies[name]
		target, ok := setup.Dependencies[name]
		if !ok || target.Target == "" {
			if err := dependencyFailure(name, check, errors.New("missing target")); err != nil {
				return err
			}
			continue
		}

		timeout := time.Duration(check.TimeoutMS) * time.Millisecond
		if timeout <= 0 {
			timeout = time.Second
		}
		probeCtx, cancel := context.WithTimeout(ctx, timeout)
		err := probe(probeCtx, check, target.Target)
		cancel()
		if err != nil {
			if failure := dependencyFailure(name, check, err); failure != nil {
				return failure
			}
			continue
		}
		slog.Info("dependency healthcheck passed", "dependency", name, "kind", check.Kind)
	}
	return nil
}

func dependencyFailure(name string, check config.DependencyCheck, err error) error {
	if check.Policy == "advisory" {
		slog.Warn("dependency healthcheck failed", "dependency", name, "kind", check.Kind, "policy", check.Policy)
		return nil
	}
	return fmt.Errorf("required dependency healthcheck failed: %s", name)
}

func probe(ctx context.Context, check config.DependencyCheck, target string) error {
	switch check.Kind {
	case "tcp":
		return probeTCP(ctx, target)
	case "filesystem":
		return probeFilesystem(ctx, target, check.Access)
	default:
		return errors.New("unsupported dependency kind")
	}
}

func probeTCP(ctx context.Context, target string) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", target)
	if err != nil {
		return err
	}
	return conn.Close()
}

func probeFilesystem(ctx context.Context, target string, access []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	for _, permission := range access {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch permission {
		case "exists":
		case "read":
			file, err := os.Open(target)
			if err != nil {
				return err
			}
			if err := file.Close(); err != nil {
				return err
			}
		case "write":
			if !info.IsDir() {
				return errors.New("filesystem write checks require a directory")
			}
			file, err := os.CreateTemp(target, ".deploy-agent-health-*")
			if err != nil {
				return err
			}
			name := file.Name()
			closeErr := file.Close()
			removeErr := os.Remove(name)
			if closeErr != nil {
				return closeErr
			}
			if removeErr != nil {
				return removeErr
			}
		default:
			return errors.New("unsupported filesystem access")
		}
	}
	return nil
}
