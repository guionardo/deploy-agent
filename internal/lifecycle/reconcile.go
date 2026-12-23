// Package lifecycle reconciles one in-process application instance.
package lifecycle

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guionardo/deploy-agent/internal/collector"
	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/guionardo/deploy-agent/internal/environment"
	"github.com/guionardo/deploy-agent/internal/health"
	"github.com/guionardo/deploy-agent/internal/observability"
	localotlp "github.com/guionardo/deploy-agent/internal/otlp"
	"github.com/guionardo/deploy-agent/internal/process"
	"github.com/guionardo/deploy-agent/internal/proxy"
	runtimeprovider "github.com/guionardo/deploy-agent/internal/runtime"
	"github.com/guionardo/go/processmetrics"
)

const (
	StateIdle     = "idle"
	StateStarting = "starting"
	StateActive   = "active"
	StateStopping = "stopping"
	StateFailed   = "failed"
)

type persistedState struct {
	State    string `json:"state"`
	Revision string `json:"revision,omitempty"`
	Updated  string `json:"updated"`
}

type event struct {
	Time          string `json:"time"`
	Type          string `json:"type"`
	Setup         string `json:"setup"`
	Operation     string `json:"operation"`
	PreviousState string `json:"previous_state,omitempty"`
	NextState     string `json:"next_state"`
	State         string `json:"state"`
	Revision      string `json:"revision,omitempty"`
	Outcome       string `json:"outcome"`
}

// Manager owns one setup's process and durable lifecycle evidence.
type Manager struct {
	mu               sync.Mutex
	statePath        string
	eventPath        string
	setupID          string
	operation        string
	current          *process.Instance
	state            persistedState
	proxy            *proxy.Proxy
	publishers       []*observability.Publisher
	resourceMetrics  *observability.ResourceMetrics
	localOTLP        *localotlp.Endpoint
	collector        *collector.Supervisor
	consoleCollector *collector.Supervisor
	restartCount     int
}

// AttachProxy makes successful reconciliations switch traffic to the ready
// candidate before the previous process is stopped.
func (m *Manager) AttachProxy(value *proxy.Proxy) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.proxy = value
}

// RestartPolicy limits automatic restarts after an unexpected process exit.
type RestartPolicy struct {
	MaxAttempts int
	Backoff     time.Duration
}

// New creates a manager rooted beside setupPath.
func New(setupPath string) (*Manager, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(setupPath)
	if err != nil {
		return nil, fmt.Errorf("setup path: %w", err)
	}
	dir := filepath.Join(filepath.Dir(abs), ".deploy-agent", setup.Name)
	if runtime.GOOS == "windows" {
		dir = filepath.Join(filepath.Dir(abs), ".deploy-agent-"+setup.Name+"-lifecycle")
	}
	mode := os.FileMode(0700)
	if runtime.GOOS == "windows" {
		mode = 0777
	}
	if err := os.MkdirAll(dir, mode); err != nil {
		return nil, fmt.Errorf("lifecycle directory: %w", err)
	}
	manager := &Manager{
		statePath: filepath.Join(dir, "lifecycle.json"),
		eventPath: filepath.Join(dir, "events.jsonl"),
		setupID:   setup.Name,
		state:     persistedState{State: StateIdle},
	}
	if setup.Observability.OTLP != nil {
		endpoint, endpointErr := localotlp.Start(localotlp.Config{
			Sinks:        setup.Observability.OTLP.Sinks,
			Endpoint:     setup.Observability.OTLP.Endpoint,
			MaxBodyBytes: setup.Observability.OTLP.MaxBodyBytes,
		}, os.Stdout)
		if endpointErr != nil {
			return nil, fmt.Errorf("observability otlp: %w", endpointErr)
		}
		manager.localOTLP = endpoint
	}
	if setup.Observability.Resources != nil && manager.localOTLP != nil {
		resourceMetrics, metricsErr := observability.NewResourceMetrics(manager.localOTLP.URL())
		if metricsErr != nil {
			_ = manager.localOTLP.Close(context.Background())
			return nil, metricsErr
		}
		manager.resourceMetrics = resourceMetrics
	}
	endpoints := []string{setup.Observability.Endpoint}
	if setup.Observability.Collector != nil {
		endpoints = append(endpoints, collectorLogsEndpoint(setup.Observability.Collector.Endpoint))
	}
	if setup.Observability.ConsoleCollector != nil {
		endpoints = append(endpoints, collectorLogsEndpoint(setup.Observability.ConsoleCollector.Endpoint))
	}
	seenEndpoints := map[string]struct{}{}
	for _, endpoint := range endpoints {
		if endpoint == "" {
			continue
		}
		if _, seen := seenEndpoints[endpoint]; seen {
			continue
		}
		seenEndpoints[endpoint] = struct{}{}
		publisher, publisherErr := observability.New(endpoint)
		if publisherErr != nil {
			if manager.resourceMetrics != nil {
				_ = manager.resourceMetrics.Shutdown(context.Background())
			}
			if manager.localOTLP != nil {
				_ = manager.localOTLP.Close(context.Background())
			}
			return nil, fmt.Errorf("observability: %w", publisherErr)
		}
		manager.publishers = append(manager.publishers, publisher)
	}
	if err := manager.loadState(); err != nil {
		if manager.resourceMetrics != nil {
			_ = manager.resourceMetrics.Shutdown(context.Background())
		}
		if manager.localOTLP != nil {
			_ = manager.localOTLP.Close(context.Background())
		}
		return nil, err
	}
	return manager, nil
}

func collectorLogsEndpoint(endpoint string) string {
	if strings.HasSuffix(strings.TrimRight(endpoint, "/"), "/v1/logs") {
		return endpoint
	}
	return strings.TrimRight(endpoint, "/") + "/v1/logs"
}

// Close flushes optional observability events without affecting lifecycle state.
func (m *Manager) Close(ctx context.Context) error {
	if m.resourceMetrics != nil {
		_ = m.resourceMetrics.Shutdown(ctx)
		m.resourceMetrics = nil
	}
	if m.localOTLP != nil {
		_ = m.localOTLP.Close(ctx)
		m.localOTLP = nil
	}
	if m.collector != nil {
		_ = m.collector.Stop(ctx)
		m.collector = nil
	}
	if m.consoleCollector != nil {
		_ = m.consoleCollector.Stop(ctx)
		m.consoleCollector = nil
	}
	var closeErr error
	for _, publisher := range m.publishers {
		closeErr = errors.Join(closeErr, publisher.Shutdown(ctx))
	}
	m.publishers = nil
	return closeErr
}

// Reconcile starts a new process when the desired command or environment
// revision changes. baseEnv must be an explicit allowlist, not os.Environ().
func (m *Manager) Reconcile(ctx context.Context, manifestPath, setupPath string, baseEnv []string, healthURL string) error {
	manifest, err := config.LoadManifest(manifestPath)
	if err != nil {
		return err
	}
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return err
	}
	resolved, err := environment.Resolve(manifestPath, setupPath, parseEnvironment(baseEnv))
	if err != nil {
		return err
	}
	localEndpoint := ""
	if m.localOTLP != nil {
		localEndpoint = m.localOTLP.URL()
	}
	injectObservabilityEndpointAt(resolved, baseEnv, setup, localEndpoint)
	env, err := environment.Apply(baseEnv, resolved)
	if err != nil {
		return err
	}
	command, err := runtimeprovider.Command(manifest)
	if err != nil {
		return err
	}
	if err := runtimeprovider.Validate(command); err != nil {
		return err
	}
	revision := revision(manifest.Command, env)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.operation = newOperationID()
	m.ensureCollector(ctx, setupPath, setup)
	if m.current != nil {
		select {
		case <-m.current.Done():
			m.current = nil
			_ = m.transition(StateFailed, "process_exited", m.state.Revision)
		default:
		}
	}
	if m.current != nil && m.state.State == StateActive && m.state.Revision == revision {
		return nil
	}
	if m.current != nil && m.state.State == StateActive && m.state.Revision != revision {
		if err := m.recordEvent("configuration_changed", revision); err != nil {
			return err
		}
	}
	if err := health.CheckDependencies(ctx, manifest, setup, setupPath); err != nil {
		_ = m.transition(StateFailed, "dependency_readiness_failed", revision)
		return err
	}
	if err := m.recordEvent("dependency_readiness_passed", revision); err != nil {
		return err
	}
	if err := m.transition(StateStarting, "start_requested", revision); err != nil {
		return err
	}
	candidate, err := process.Start(process.Spec{
		Command:     command,
		Directory:   filepath.Dir(manifestPath),
		Environment: env,
	})
	if err != nil {
		_ = m.transition(StateFailed, "start_failed", revision)
		return errors.New("start application process")
	}
	if healthURL != "" {
		if err := process.WaitReady(ctx, healthURL, nil, 100*time.Millisecond); err != nil {
			_ = candidate.Stop(context.Background())
			_ = m.transition(StateFailed, "readiness_failed", revision)
			return errors.New("application readiness failed")
		}
	}
	if m.proxy != nil {
		target, err := proxyTarget(healthURL)
		if err != nil {
			_ = candidate.Stop(context.Background())
			_ = m.transition(StateFailed, "proxy_target_invalid", revision)
			return errors.New("proxy backend unavailable")
		}
		if err := m.proxy.Switch(target); err != nil {
			_ = candidate.Stop(context.Background())
			_ = m.transition(StateFailed, "proxy_switch_failed", revision)
			return errors.New("switch proxy backend")
		}
		if err := m.proxy.DrainPrevious(ctx); err != nil {
			_ = candidate.Stop(context.Background())
			_ = m.transition(StateFailed, "proxy_drain_failed", revision)
			return errors.New("drain previous proxy backend")
		}
	}
	if m.current != nil {
		if err := m.current.Stop(ctx); err != nil {
			_ = candidate.Stop(context.Background())
			_ = m.transition(StateFailed, "stop_previous_failed", revision)
			return errors.New("stop previous application process")
		}
	}
	m.current = candidate
	if err := m.transition(StateActive, "process_active", revision); err != nil {
		return err
	}
	m.startResourceMetrics(ctx, candidate, setup)
	return nil
}

func (m *Manager) startResourceMetrics(ctx context.Context, instance *process.Instance, setup config.Setup) {
	if m.resourceMetrics == nil || setup.Observability.Resources == nil {
		return
	}
	sampler, err := processmetrics.New(int32(instance.PID()), setup.Observability.Resources.Interval)
	if err != nil {
		_ = m.recordEventOutcome("resource_metrics_start_failed", m.state.Revision, "failure")
		return
	}
	interval := setup.Observability.Resources.Interval
	restartCount := m.restartCount
	resourceMetrics := m.resourceMetrics
	started := time.Now()
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-instance.Done():
				return
			case <-ticker.C:
				sample, sampleErr := sampler.Sample(ctx)
				if sampleErr != nil {
					return
				}
				resourceMetrics.Record(ctx, sample, setup.Name, time.Since(started), restartCount)
			}
		}
	}()
}

func proxyTarget(healthURL string) (*url.URL, error) {
	target, err := url.Parse(healthURL)
	if err != nil || target.Scheme == "" || target.Host == "" || target.User != nil {
		return nil, errors.New("invalid proxy target")
	}
	return &url.URL{Scheme: target.Scheme, Host: target.Host}, nil
}

// Stop stops the active process and persists the idle state.
func (m *Manager) Stop(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.operation = newOperationID()
	if m.current == nil && m.collector == nil && m.consoleCollector == nil {
		return m.transition(StateIdle, "stop_noop", m.state.Revision)
	}
	if err := m.transition(StateStopping, "stop_requested", m.state.Revision); err != nil {
		return err
	}
	if m.proxy != nil {
		if err := m.proxy.Drain(ctx); err != nil {
			_ = m.transition(StateFailed, "proxy_drain_failed", m.state.Revision)
			return errors.New("drain proxy")
		}
	}
	if m.current != nil {
		if err := m.current.Stop(ctx); err != nil {
			_ = m.transition(StateFailed, "stop_failed", m.state.Revision)
			return errors.New("stop application process")
		}
		m.current = nil
	}
	if m.collector != nil {
		if err := m.collector.Stop(ctx); err != nil {
			_ = m.recordEventOutcome("collector_stop_failed", m.state.Revision, "failure")
		} else {
			_ = m.recordEvent("collector_stopped", m.state.Revision)
		}
		m.collector = nil
	}
	if m.consoleCollector != nil {
		if err := m.consoleCollector.Stop(ctx); err != nil {
			_ = m.recordEventOutcome("console_collector_stop_failed", m.state.Revision, "failure")
		} else {
			_ = m.recordEvent("console_collector_stopped", m.state.Revision)
		}
		m.consoleCollector = nil
	}
	return m.transition(StateIdle, "process_idle", "")
}

func (m *Manager) ensureCollector(ctx context.Context, setupPath string, setup config.Setup) {
	if setup.Observability.Collector != nil && m.collector == nil {
		value := setup.Observability.Collector
		manager, err := startCollector(ctx, setupPath, value, nil, nil)
		if err != nil {
			_ = m.recordEventOutcome("collector_start_failed", "", "failure")
		} else {
			m.collector = manager
			_ = m.recordEvent("collector_started", "")
		}
	}
	if setup.Observability.ConsoleCollector != nil && m.consoleCollector == nil {
		value := setup.Observability.ConsoleCollector
		manager, err := startCollector(ctx, setupPath, value, os.Stdout, os.Stderr)
		if err != nil {
			_ = m.recordEventOutcome("console_collector_start_failed", "", "failure")
		} else {
			m.consoleCollector = manager
			_ = m.recordEvent("console_collector_started", "")
		}
	}
}

func startCollector(ctx context.Context, setupPath string, value *config.CollectorConfig, stdout, stderr *os.File) (*collector.Supervisor, error) {
	return collector.Start(ctx, collector.Spec{
		Command:     value.Command,
		Directory:   filepath.Dir(setupPath),
		Readiness:   value.Readiness,
		SHA256:      value.SHA256,
		MaxRestarts: value.MaxRestarts,
		Backoff:     value.Backoff,
		Stdout:      stdout,
		Stderr:      stderr,
	})
}

// Monitor reconciles and keeps the process running until the context is
// cancelled or the restart budget is exhausted.
func (m *Manager) Monitor(ctx context.Context, manifestPath, setupPath string, baseEnv []string, healthURL string, policy RestartPolicy) error {
	attempts := 0
	for {
		if err := m.Reconcile(ctx, manifestPath, setupPath, baseEnv, healthURL); err != nil {
			return err
		}
		m.mu.Lock()
		current := m.current
		m.mu.Unlock()
		select {
		case <-current.Done():
			_ = current.Wait()
			m.mu.Lock()
			m.current = nil
			m.restartCount++
			m.operation = newOperationID()
			_ = m.transition(StateFailed, "process_crashed", m.state.Revision)
			m.mu.Unlock()
			attempts++
			if attempts > policy.MaxAttempts {
				return errors.New("restart policy exhausted")
			}
			if policy.Backoff > 0 {
				timer := time.NewTimer(policy.Backoff)
				select {
				case <-timer.C:
				case <-ctx.Done():
					if !timer.Stop() {
						<-timer.C
					}
					return ctx.Err()
				}
			}
		case <-ctx.Done():
			_ = m.Stop(context.Background())
			return ctx.Err()
		}
	}
}

func (m *Manager) loadState() error {
	data, err := os.ReadFile(m.statePath)
	if errors.Is(err, os.ErrNotExist) {
		return m.persist()
	}
	if err != nil {
		return fmt.Errorf("read lifecycle state: %w", err)
	}
	if err := json.Unmarshal(data, &m.state); err != nil {
		return errors.New("invalid lifecycle state")
	}
	return nil
}

func (m *Manager) transition(state, kind, revision string) error {
	if m.operation == "" {
		m.operation = newOperationID()
	}
	previous := m.state.State
	m.state = persistedState{State: state, Revision: revision, Updated: time.Now().UTC().Format(time.RFC3339Nano)}
	if err := m.persist(); err != nil {
		return err
	}
	return m.log(event{Time: m.state.Updated, Type: kind, Setup: m.setupID, Operation: m.operation, PreviousState: previous, NextState: state, State: state, Revision: revision, Outcome: "success"})
}

func (m *Manager) recordEvent(kind, revision string) error {
	return m.recordEventOutcome(kind, revision, "success")
}

func (m *Manager) recordEventOutcome(kind, revision, outcome string) error {
	if m.operation == "" {
		m.operation = newOperationID()
	}
	return m.log(event{
		Time:          time.Now().UTC().Format(time.RFC3339Nano),
		Type:          kind,
		Setup:         m.setupID,
		Operation:     m.operation,
		PreviousState: m.state.State,
		NextState:     m.state.State,
		State:         m.state.State,
		Revision:      revision,
		Outcome:       outcome,
	})
}

// RecordDiscovery writes a sanitized release-discovery event to the setup
// lifecycle log and publishes it when observability is configured.
func RecordDiscovery(ctx context.Context, setupPath, status, revision, outcome string) error {
	return recordAdministrative(ctx, setupPath, "release_discovery_"+status, revision, outcome)
}

// RecordAdministrative writes a sanitized local administrative event and
// publishes it when observability is configured.
func RecordAdministrative(ctx context.Context, setupPath, kind, revision, outcome string) error {
	return recordAdministrative(ctx, setupPath, kind, revision, outcome)
}

func recordAdministrative(ctx context.Context, setupPath, kind, revision, outcome string) error {
	manager, err := New(setupPath)
	if err != nil {
		return err
	}
	eventErr := manager.recordEventOutcome(kind, revision, outcome)
	closeErr := manager.Close(ctx)
	if eventErr != nil {
		return eventErr
	}
	return closeErr
}

func (m *Manager) persist() error {
	data, err := json.Marshal(m.state)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(m.statePath), ".lifecycle-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, m.statePath)
}

func (m *Manager) log(value event) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(m.eventPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.Write(append(data, '\n'))
	if err == nil {
		for _, publisher := range m.publishers {
			publisher.Publish(value.Type, value.Setup, data)
		}
	}
	return err
}

func revision(command, env []string) string {
	values := append([]string{}, command...)
	values = append(values, env...)
	sort.Strings(values)
	hash := sha256.Sum256([]byte(strings.Join(values, "\x00")))
	return hex.EncodeToString(hash[:])
}

func parseEnvironment(entries []string) map[string]string {
	values := make(map[string]string, len(entries))
	for _, entry := range entries {
		name, value, ok := strings.Cut(entry, "=")
		if ok {
			values[name] = value
		}
	}
	return values
}

func newOperationID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err == nil {
		return hex.EncodeToString(value[:])
	}
	hash := sha256.Sum256([]byte(time.Now().UTC().String()))
	return hex.EncodeToString(hash[:])
}
