// Package process provides the cross-platform process boundary used by the
// lifecycle supervisor.
package process

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Spec describes one application process. Environment must be an explicit
// allowlist produced by environment.Apply; nil means an empty environment.
type Spec struct {
	Command     []string
	Directory   string
	Environment []string
	Stdout      io.Writer
	Stderr      io.Writer
}

// Instance is a started process with a single wait result.
type Instance struct {
	command *exec.Cmd
	done    chan struct{}
	waitErr error
	stop    sync.Once
}

// PID returns the operating-system process identifier.
func (i *Instance) PID() int {
	if i == nil || i.command == nil || i.command.Process == nil {
		return 0
	}
	return i.command.Process.Pid
}

// Start launches the command without invoking a shell.
func Start(spec Spec) (*Instance, error) {
	if len(spec.Command) == 0 || strings.TrimSpace(spec.Command[0]) == "" {
		return nil, errors.New("process command requires an executable")
	}
	for _, arg := range spec.Command {
		if strings.ContainsRune(arg, 0) {
			return nil, errors.New("process command contains a NUL byte")
		}
	}
	command := exec.Command(spec.Command[0], spec.Command[1:]...)
	command.Dir = spec.Directory
	command.Env = append([]string{}, spec.Environment...)
	command.Stdout = spec.Stdout
	command.Stderr = spec.Stderr
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("start process: %w", err)
	}
	instance := &Instance{command: command, done: make(chan struct{})}
	go func() {
		instance.waitErr = command.Wait()
		close(instance.done)
	}()
	return instance, nil
}

// Wait returns the process exit result.
func (i *Instance) Wait() error {
	<-i.done
	return i.waitErr
}

// Done is closed when the process exits.
func (i *Instance) Done() <-chan struct{} {
	return i.done
}

// Stop requests interruption on Unix and uses termination on Windows. If the
// process does not exit before ctx expires, it is killed.
func (i *Instance) Stop(ctx context.Context) error {
	var signalErr error
	i.stop.Do(func() {
		if runtime.GOOS == "windows" {
			signalErr = i.command.Process.Kill()
			return
		}
		signalErr = i.command.Process.Signal(os.Interrupt)
		if signalErr != nil && !errors.Is(signalErr, os.ErrProcessDone) {
			_ = i.command.Process.Kill()
		}
	})
	select {
	case <-i.done:
		return nil
	case <-ctx.Done():
		_ = i.command.Process.Kill()
		<-i.done
		return ctx.Err()
	}
}

// WaitReady polls an HTTP readiness endpoint until it returns a 2xx status or
// ctx expires. Response bodies are discarded and never included in errors.
func WaitReady(ctx context.Context, endpoint string, client *http.Client, interval time.Duration) error {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return errors.New("invalid readiness endpoint")
	}
	if client == nil {
		client = http.DefaultClient
	}
	if interval <= 0 {
		interval = 100 * time.Millisecond
	}
	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return errors.New("create readiness request")
		}
		response, err := client.Do(request)
		if err == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices {
				return nil
			}
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return errors.New("readiness check timed out")
		case <-timer.C:
		}
	}
}
