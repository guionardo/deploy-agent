package health

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sort"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/guionardo/deploy-agent/internal/setupstore"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/sijms/go-ora/v2"
	_ "modernc.org/sqlite"
)

// CheckDependencies runs the manifest's opt-in dependency probes before activation.
// Targets come from setup so a release cannot redirect a probe to an arbitrary host or path.
func CheckDependencies(ctx context.Context, manifest config.Manifest, setup config.Setup, setupPath string) error {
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
		err := probe(probeCtx, check, target, setupPath)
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

func probe(ctx context.Context, check config.DependencyCheck, target config.DependencyTarget, setupPath string) error {
	switch check.Kind {
	case "tcp":
		return probeTCP(ctx, target.Target)
	case "filesystem":
		return probeFilesystem(ctx, target.Target, check.Access, check.MinFreeBytes)
	case "database":
		return probeDatabase(ctx, check.Engine, target.Connection, setupPath)
	default:
		return errors.New("unsupported dependency kind")
	}
}

func probeDatabase(ctx context.Context, engine, reference, setupPath string) error {
	_, name, ok := strings.Cut(reference, ":")
	if !ok {
		return errors.New("invalid database connection reference")
	}
	connection, exists, err := setupstore.SecretGet(setupPath, name)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("database connection secret is not configured")
	}
	driver := map[string]string{"postgres": "pgx", "mysql": "mysql", "sqlite": "sqlite", "oracle": "oracle"}[engine]
	if driver == "" {
		return errors.New("unsupported database engine")
	}
	database, err := sql.Open(driver, connection)
	if err != nil {
		return err
	}
	defer database.Close()
	return database.PingContext(ctx)
}

func probeTCP(ctx context.Context, target string) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", target)
	if err != nil {
		return err
	}
	return conn.Close()
}

func probeFilesystem(ctx context.Context, target string, access []string, minFreeBytes uint64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if minFreeBytes > 0 {
		freeBytes, err := availableSpace(target)
		if err != nil {
			return err
		}
		if freeBytes < minFreeBytes {
			return fmt.Errorf("filesystem has %d free bytes, requires %d", freeBytes, minFreeBytes)
		}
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
