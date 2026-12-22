// Package collector supervises one setup-dedicated OpenTelemetry Collector.
package collector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/guionardo/deploy-agent/internal/process"
)

const readinessTimeout = 2 * time.Second

type Spec struct {
	Command     []string
	Directory   string
	Environment []string
	Readiness   string
	SHA256      string
	MaxRestarts int
	Backoff     time.Duration
	Stdout      io.Writer
	Stderr      io.Writer
}

type Supervisor struct {
	mu      sync.Mutex
	ctx     context.Context
	stop    context.CancelFunc
	current *process.Instance
	done    chan struct{}
	spec    Spec
}

// Start verifies and starts a Collector, returning an error when its initial
// readiness check fails. The caller may continue application startup because
// Collector availability is deliberately not an application readiness gate.
func Start(ctx context.Context, spec Spec) (*Supervisor, error) {
	if err := verifyExecutable(spec.Command, spec.SHA256); err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	supervisor := &Supervisor{ctx: runCtx, stop: cancel, done: make(chan struct{}), spec: spec}
	if err := supervisor.startCurrent(runCtx); err != nil {
		cancel()
		return nil, err
	}
	go supervisor.monitor()
	return supervisor, nil
}

func (s *Supervisor) startCurrent(ctx context.Context) error {
	instance, err := process.Start(process.Spec{
		Command:     s.spec.Command,
		Directory:   s.spec.Directory,
		Environment: s.spec.Environment,
		Stdout:      s.spec.Stdout,
		Stderr:      s.spec.Stderr,
	})
	if err != nil {
		return fmt.Errorf("collector: %w", err)
	}
	s.mu.Lock()
	s.current = instance
	s.mu.Unlock()
	readyCtx, cancel := context.WithTimeout(ctx, readinessTimeout)
	err = process.WaitReady(readyCtx, s.spec.Readiness, nil, 100*time.Millisecond)
	cancel()
	if err != nil {
		_ = instance.Stop(context.Background())
		s.mu.Lock()
		s.current = nil
		s.mu.Unlock()
		return errors.New("collector: readiness failed")
	}
	return nil
}

func (s *Supervisor) monitor() {
	defer close(s.done)
	attempts := 0
	for {
		s.mu.Lock()
		current := s.current
		s.mu.Unlock()
		if current == nil {
			attempts++
			if attempts > s.spec.MaxRestarts {
				return
			}
			if !waitBackoff(s.ctx, s.spec.Backoff) {
				return
			}
			_ = s.startCurrent(s.ctx)
			continue
		}
		select {
		case <-s.ctx.Done():
			return
		case <-current.Done():
		}
		if s.ctx.Err() != nil {
			return
		}
		attempts++
		if attempts > s.spec.MaxRestarts {
			return
		}
		if !waitBackoff(s.ctx, s.spec.Backoff) {
			return
		}
		if err := s.startCurrent(s.ctx); err != nil {
			continue
		}
	}
}

func waitBackoff(ctx context.Context, backoff time.Duration) bool {
	if backoff <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(backoff)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (s *Supervisor) Stop(ctx context.Context) error {
	s.stop()
	s.mu.Lock()
	current := s.current
	s.mu.Unlock()
	if current != nil {
		_ = current.Stop(ctx)
	}
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func verifyExecutable(command []string, expected string) error {
	if len(command) == 0 || command[0] == "" {
		return errors.New("collector: command requires an executable")
	}
	executable, err := exec.LookPath(command[0])
	if err != nil {
		return errors.New("collector: executable is unavailable")
	}
	file, err := os.Open(executable)
	if err != nil {
		return errors.New("collector: executable cannot be read")
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		_ = file.Close()
		return errors.New("collector: executable digest failed")
	}
	if err := file.Close(); err != nil {
		return errors.New("collector: executable cannot be closed")
	}
	actual := hex.EncodeToString(hash.Sum(nil))
	if actual != expected {
		return errors.New("collector: executable digest mismatch")
	}
	return nil
}
