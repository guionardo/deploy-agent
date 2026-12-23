package config

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type manifest struct {
	SchemaVersion int `toml:"schema-version"`
	Application   struct{ Name string }
	Runtime       struct{ Provider, Version string }
	Dependencies  map[string]DependencyCheck
	Process       struct {
		Web struct {
			Command []string
			Health  *struct{ Path string }
			Proxy   *struct {
				Retry *struct {
					MaxAttempts  int `toml:"max-attempts"`
					BackoffMS    int `toml:"backoff-ms"`
					MaxBackoffMS int `toml:"max-backoff-ms"`
				}
			}
			Restart *struct {
				MaxAttempts int `toml:"max-attempts"`
				BackoffMS   int `toml:"backoff-ms"`
			}
			Environment map[string]string
			Dotenv      []string
		}
	}
}

// Manifest contains the validated deployment declarations consumed by the
// runtime provider.
type Manifest struct {
	Command      []string
	Provider     string
	Version      string
	HealthPath   string
	ProxyRetry   ProxyRetry
	Restart      ProcessRestart
	Environment  map[string]string
	Dotenv       []string
	Dependencies map[string]DependencyCheck
}

// ProxyRetry contains bounded retry settings for safe proxy requests.
type ProxyRetry struct {
	MaxAttempts  int
	BackoffMS    int
	MaxBackoffMS int
}

// ProcessRestart bounds automatic restarts after an unexpected exit.
type ProcessRestart struct {
	MaxAttempts int
	BackoffMS   int
}

type DependencyCheck struct {
	Kind         string
	Engine       string
	Policy       string
	TimeoutMS    int `toml:"timeout-ms"`
	Access       []string
	MinFreeBytes uint64 `toml:"min-free-bytes"`
}

type DependencyTarget struct {
	Target     string
	Connection string
}

type installation struct {
	Source *struct {
		SHA256     string
		URL        string
		Provider   string
		Repository string
		Release    string
		Asset      string
		Token      string
		Endpoint   string
	}
	SchemaVersion int `toml:"schema-version"`
	Setup         struct{ Name string }
	Secrets       struct {
		Provider string
		Service  string
		Account  string
	}
	Update struct {
		Retain *int `toml:"retain-releases"`
		Policy string
		Window *UpdateWindow `toml:"window"`
	}
	Data struct {
		Kind          string
		Path          string
		RetainBackups *int `toml:"retain-backups"`
	}
	Observability struct {
		Endpoint       string `toml:"endpoint"`
		InjectEndpoint bool   `toml:"inject-endpoint"`
		OTLP           *struct {
			Mode         string
			Sinks        []string
			Endpoint     string
			MaxBodyBytes int `toml:"max-body-bytes"`
		} `toml:"otlp"`
		Resources *struct {
			Enabled    bool
			IntervalMS int `toml:"interval-ms"`
		} `toml:"resources"`
		Collector *struct {
			Command     []string
			SHA256      string
			Endpoint    string
			Readiness   string
			MaxRestarts int `toml:"max-restarts"`
			BackoffMS   int `toml:"backoff-ms"`
		} `toml:"collector"`
		ConsoleCollector *struct {
			Command     []string
			SHA256      string
			Endpoint    string
			Readiness   string
			MaxRestarts int `toml:"max-restarts"`
			BackoffMS   int `toml:"backoff-ms"`
		} `toml:"console-collector"`
	}
	Dependencies map[string]DependencyTarget
}

// Setup contains the local identity and release pin used by setup-scoped
// stores.
type Setup struct {
	Name           string
	SourceSHA256   string
	SourceURL      string
	SourceProvider string
	SourceRepo     string
	SourceRelease  string
	SourceAsset    string
	SourceTokenRef string
	SourceEndpoint string
	RetainReleases int
	Data           DataConfig
	Update         UpdatePolicy
	SecretStore    SecretStore
	Observability  Observability
	Dependencies   map[string]DependencyTarget
}

// DataConfig identifies setup-local persistent data supported by recovery.
type DataConfig struct {
	Kind          string
	Path          string
	RetainBackups int
}

// UpdatePolicy contains setup-local authorization settings. It is parsed and
// validated here; installation decisions remain in the reconciliation layer.
type UpdatePolicy struct {
	Mode   string
	Window *UpdateWindow
}

// UpdateWindow is an optional IANA-timezone maintenance window.
type UpdateWindow struct {
	Timezone string
	Days     []string
	Start    string
	End      string
}

// Observability configures optional lifecycle event publication.
type Observability struct {
	Endpoint         string
	InjectEndpoint   bool
	OTLP             *OTLPConfig
	Resources        *ResourceMetricsConfig
	Collector        *CollectorConfig
	ConsoleCollector *CollectorConfig
}

// OTLPConfig selects the optional local OTLP/HTTP endpoint.
type OTLPConfig struct {
	Sinks        []string
	Endpoint     string
	MaxBodyBytes int
}

// ResourceMetricsConfig controls process resource metrics for the active application.
type ResourceMetricsConfig struct {
	Enabled  bool
	Interval time.Duration
}

// CollectorConfig selects an optional setup-dedicated Collector process.
type CollectorConfig struct {
	Command     []string
	SHA256      string
	Endpoint    string
	Readiness   string
	MaxRestarts int
	Backoff     time.Duration
}

// SecretStore selects the setup's encrypted secret-key provider.
type SecretStore struct {
	Provider string
	Service  string
	Account  string
}

// Validate checks the two v1 documents without loading a runtime or resolving secrets.
func Validate(manifestPath, setupPath string) error {
	manifest, err := LoadManifest(manifestPath)
	if err != nil {
		return err
	}
	setup, err := LoadSetupConfig(setupPath)
	if err != nil {
		return err
	}
	for name := range manifest.Dependencies {
		target, ok := setup.Dependencies[name]
		if manifest.Dependencies[name].Kind == "database" {
			if !ok || strings.TrimSpace(target.Connection) == "" {
				return fmt.Errorf("setup: dependency %q requires a connection reference", name)
			}
			continue
		}
		if !ok || strings.TrimSpace(target.Target) == "" {
			return fmt.Errorf("setup: dependency %q requires a target", name)
		}
	}
	return nil
}

// LoadManifest validates and loads the runtime-agnostic manifest declarations.
func LoadManifest(manifestPath string) (Manifest, error) {
	var app manifest
	if err := decode(manifestPath, &app); err != nil {
		return Manifest{}, fmt.Errorf("manifest: %w", err)
	}
	if app.SchemaVersion != 1 {
		return Manifest{}, errors.New("manifest: schema-version must be 1")
	}
	if strings.TrimSpace(app.Application.Name) == "" {
		return Manifest{}, errors.New("manifest: application.name is required")
	}
	if strings.TrimSpace(app.Runtime.Provider) == "" {
		return Manifest{}, errors.New("manifest: runtime.provider is required")
	}
	web := app.Process.Web
	if len(web.Command) == 0 || strings.TrimSpace(web.Command[0]) == "" {
		return Manifest{}, errors.New("manifest: process.web.command requires an executable")
	}
	for _, arg := range web.Command {
		if strings.ContainsRune(arg, 0) {
			return Manifest{}, errors.New("manifest: process.web.command contains a NUL byte")
		}
	}
	if h := web.Health; h != nil {
		u, err := url.ParseRequestURI(h.Path)
		if err != nil || !strings.HasPrefix(h.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(h.Path, " #?") {
			return Manifest{}, errors.New("manifest: process.web.health.path must be an absolute URL path")
		}
	}
	retry := ProxyRetry{MaxAttempts: 2, BackoffMS: 50, MaxBackoffMS: 500}
	if web.Proxy != nil && web.Proxy.Retry != nil {
		retry = ProxyRetry{
			MaxAttempts:  web.Proxy.Retry.MaxAttempts,
			BackoffMS:    web.Proxy.Retry.BackoffMS,
			MaxBackoffMS: web.Proxy.Retry.MaxBackoffMS,
		}
		if retry.MaxAttempts < 1 || retry.MaxAttempts > 10 {
			return Manifest{}, errors.New("manifest: process.web.proxy.retry.max-attempts must be between 1 and 10")
		}
		if retry.BackoffMS < 0 || retry.MaxBackoffMS < retry.BackoffMS || retry.MaxBackoffMS > 60000 {
			return Manifest{}, errors.New("manifest: process.web.proxy.retry backoff values are invalid")
		}
	}
	restart := ProcessRestart{MaxAttempts: 2, BackoffMS: 100}
	if web.Restart != nil {
		restart = ProcessRestart{MaxAttempts: web.Restart.MaxAttempts, BackoffMS: web.Restart.BackoffMS}
		if restart.MaxAttempts < 1 || restart.MaxAttempts > 10 || restart.BackoffMS < 0 || restart.BackoffMS > 60000 {
			return Manifest{}, errors.New("manifest: process.web.restart values are invalid")
		}
	}
	for name, reference := range web.Environment {
		if err := validateEnvironmentReference(name, reference); err != nil {
			return Manifest{}, fmt.Errorf("manifest: %w", err)
		}
	}
	for _, path := range web.Dotenv {
		if path == "" || filepath.IsAbs(path) || !filepath.IsLocal(path) {
			return Manifest{}, errors.New("manifest: process.web.dotenv paths must be non-empty relative local paths")
		}
	}
	if web.Environment == nil {
		web.Environment = map[string]string{}
	}
	dependencies, err := validateDependencyChecks(app.Dependencies)
	if err != nil {
		return Manifest{}, err
	}
	manifest := Manifest{
		Command:      append([]string{}, web.Command...),
		Provider:     app.Runtime.Provider,
		Version:      app.Runtime.Version,
		ProxyRetry:   retry,
		Restart:      restart,
		Environment:  web.Environment,
		Dotenv:       append([]string{}, web.Dotenv...),
		Dependencies: dependencies,
	}
	if web.Health != nil {
		manifest.HealthPath = web.Health.Path
	}
	return manifest, nil
}

func validateDependencyChecks(values map[string]DependencyCheck) (map[string]DependencyCheck, error) {
	if values == nil {
		return map[string]DependencyCheck{}, nil
	}
	result := make(map[string]DependencyCheck, len(values))
	for name, check := range values {
		if !validEnvironmentName(name) {
			return nil, errors.New("manifest: dependencies contains an invalid name")
		}
		if check.Kind != "tcp" && check.Kind != "filesystem" && check.Kind != "database" {
			return nil, fmt.Errorf("manifest: dependency %q kind must be tcp, filesystem, or database", name)
		}
		if check.Kind == "database" && check.Engine != "postgres" && check.Engine != "mysql" && check.Engine != "sqlite" && check.Engine != "oracle" {
			return nil, fmt.Errorf("manifest: dependency %q database engine must be postgres, mysql, sqlite, or oracle", name)
		}
		if check.Kind != "database" && check.Engine != "" {
			return nil, fmt.Errorf("manifest: dependency %q engine is only valid for database checks", name)
		}
		if check.Policy == "" {
			check.Policy = "required"
		}
		if check.Policy != "required" && check.Policy != "advisory" {
			return nil, fmt.Errorf("manifest: dependency %q policy must be required or advisory", name)
		}
		if check.TimeoutMS == 0 {
			check.TimeoutMS = 1000
		}
		if check.TimeoutMS < 1 || check.TimeoutMS > 60000 {
			return nil, fmt.Errorf("manifest: dependency %q timeout-ms must be between 1 and 60000", name)
		}
		if check.Kind == "filesystem" {
			if len(check.Access) == 0 {
				check.Access = []string{"exists"}
			}
			seen := make(map[string]bool, len(check.Access))
			for _, access := range check.Access {
				if access != "exists" && access != "read" && access != "write" {
					return nil, fmt.Errorf("manifest: dependency %q filesystem access must be exists, read, or write", name)
				}
				if seen[access] {
					return nil, fmt.Errorf("manifest: dependency %q filesystem access is duplicated", name)
				}
				seen[access] = true
			}
		} else if len(check.Access) != 0 {
			return nil, fmt.Errorf("manifest: dependency %q %s does not support access", name, check.Kind)
		}
		if check.Kind != "filesystem" && check.MinFreeBytes != 0 {
			return nil, fmt.Errorf("manifest: dependency %q min-free-bytes is only valid for filesystem checks", name)
		}
		result[name] = check
	}
	return result, nil
}

func validateEnvironmentReference(name, reference string) error {
	if !validEnvironmentName(name) {
		return errors.New("process.web.environment contains an invalid variable name")
	}
	kind, target, ok := strings.Cut(reference, ":")
	if !ok || (kind != "env" && kind != "secret" && kind != "dotenv" && kind != "inherit") || !validEnvironmentName(target) {
		return errors.New("process.web.environment values must be env:NAME, secret:NAME, dotenv:NAME, or inherit:NAME")
	}
	return nil
}

func validEnvironmentName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

// LoadSetup validates local policy and returns the optional artifact pin.
func LoadSetup(setupPath string) (string, error) {
	setup, err := LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	return setup.SourceSHA256, nil
}

// LoadSetupConfig validates local policy and returns setup identity and pin.
func LoadSetupConfig(setupPath string) (Setup, error) {
	var local installation
	if err := decode(setupPath, &local); err != nil {
		return Setup{}, fmt.Errorf("setup: %w", err)
	}
	if local.SchemaVersion != 1 {
		return Setup{}, errors.New("setup: schema-version must be 1")
	}
	if strings.TrimSpace(local.Setup.Name) == "" {
		return Setup{}, errors.New("setup: setup.name is required")
	}
	if filepath.Base(local.Setup.Name) != local.Setup.Name || local.Setup.Name == "." || local.Setup.Name == ".." || strings.ContainsRune(local.Setup.Name, 0) {
		return Setup{}, errors.New("setup: setup.name must be a single safe path component")
	}
	if n := local.Update.Retain; n != nil && *n < 1 {
		return Setup{}, errors.New("setup: update.retain-releases must be positive")
	}
	dataConfig, err := validateDataConfig(local.Data.Kind, local.Data.Path, local.Data.RetainBackups)
	if err != nil {
		return Setup{}, err
	}
	updatePolicy, err := validateUpdatePolicy(local.Update.Policy, local.Update.Window)
	if err != nil {
		return Setup{}, err
	}
	if endpoint := strings.TrimSpace(local.Observability.Endpoint); endpoint != "" {
		parsed, err := url.Parse(endpoint)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return Setup{}, errors.New("setup: observability.endpoint must be an absolute HTTP(S) URL without credentials or fragments")
		}
		if parsed.Scheme == "http" && !loopbackHost(parsed.Hostname()) {
			return Setup{}, errors.New("setup: observability.endpoint must use HTTPS unless it targets loopback")
		}
	}
	if local.Observability.InjectEndpoint && strings.TrimSpace(local.Observability.Endpoint) == "" && local.Observability.OTLP == nil && local.Observability.Collector == nil && local.Observability.ConsoleCollector == nil {
		return Setup{}, errors.New("setup: observability.inject-endpoint requires an observability endpoint or Collector")
	}
	otlpConfig, err := validateOTLP(local.Observability.OTLP)
	if err != nil {
		return Setup{}, err
	}
	resourceMetrics, err := validateResourceMetrics(local.Observability.Resources, otlpConfig)
	if err != nil {
		return Setup{}, err
	}
	collector, err := validateCollector(local.Observability.Collector, "collector")
	if err != nil {
		return Setup{}, err
	}
	consoleCollector, err := validateCollector(local.Observability.ConsoleCollector, "console-collector")
	if err != nil {
		return Setup{}, err
	}
	setup := Setup{
		Name:           local.Setup.Name,
		RetainReleases: 0,
		Data:           dataConfig,
		Update:         updatePolicy,
		SecretStore: SecretStore{
			Provider: local.Secrets.Provider,
			Service:  local.Secrets.Service,
			Account:  local.Secrets.Account,
		},
		Observability: Observability{
			Endpoint:         strings.TrimSpace(local.Observability.Endpoint),
			InjectEndpoint:   local.Observability.InjectEndpoint,
			OTLP:             otlpConfig,
			Resources:        resourceMetrics,
			Collector:        collector,
			ConsoleCollector: consoleCollector,
		},
	}
	if setup.SecretStore.Provider == "" {
		setup.SecretStore.Provider = "file"
	}
	if setup.SecretStore.Provider != "file" && setup.SecretStore.Provider != "os" {
		return Setup{}, errors.New("setup: secrets.provider must be file or os")
	}
	if setup.SecretStore.Service == "" {
		setup.SecretStore.Service = "deploy-agent"
	}
	if setup.SecretStore.Account == "" {
		setup.SecretStore.Account = setup.Name
	}
	if setup.SecretStore.Provider == "os" && (setup.SecretStore.Service == "" || setup.SecretStore.Account == "") {
		return Setup{}, errors.New("setup: os secret provider requires secrets.service and secrets.account")
	}
	if local.Update.Retain != nil {
		setup.RetainReleases = *local.Update.Retain
	}
	setup.Dependencies = make(map[string]DependencyTarget, len(local.Dependencies))
	for name, target := range local.Dependencies {
		if !validEnvironmentName(name) {
			return Setup{}, errors.New("setup: dependencies contains an invalid name")
		}
		if target.Target == "" && target.Connection == "" {
			return Setup{}, errors.New("setup: dependencies contains an empty target")
		}
		if target.Connection != "" {
			kind, value, ok := strings.Cut(target.Connection, ":")
			if kind != "secret" || !validEnvironmentName(value) || !ok {
				return Setup{}, errors.New("setup: dependency connection must be secret:NAME")
			}
		}
		setup.Dependencies[name] = target
	}
	if local.Source == nil {
		return setup, nil
	}
	if strings.TrimSpace(local.Source.URL) == "" && strings.TrimSpace(local.Source.Provider) == "" && strings.TrimSpace(local.Source.Repository) == "" && strings.TrimSpace(local.Source.Release) == "" && strings.TrimSpace(local.Source.Asset) == "" && strings.TrimSpace(local.Source.Endpoint) == "" {
		digest, err := hex.DecodeString(local.Source.SHA256)
		if err != nil || len(digest) != sha256.Size {
			return Setup{}, errors.New("setup: source.sha256 requires 64 hexadecimal digits")
		}
		setup.SourceSHA256 = hex.EncodeToString(digest)
		return setup, nil
	}
	if sourceURL := strings.TrimSpace(local.Source.URL); sourceURL != "" {
		parsed, err := url.Parse(sourceURL)
		if err != nil || parsed.User != nil || parsed.Host == "" || parsed.Path == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return Setup{}, errors.New("setup: source.url must be an absolute HTTP(S) URL without credentials")
		}
		if parsed.Scheme == "http" && !loopbackHost(parsed.Hostname()) {
			return Setup{}, errors.New("setup: source.url must use HTTPS unless it targets loopback")
		}
		setup.SourceURL = sourceURL
	}
	provider := strings.TrimSpace(local.Source.Provider)
	if provider == "" {
		provider = "http"
		if strings.TrimSpace(local.Source.Repository) != "" {
			provider = "github-release"
		}
	}
	if provider != "http" && provider != "github-release" && provider != "gitlab-release" && provider != "gitea-release" && provider != "bitbucket-download" && provider != "bitbucket-tag" && provider != "azure-git-tag" && provider != "azure-artifact" {
		return Setup{}, errors.New("setup: source.provider must be http, github-release, gitlab-release, gitea-release, bitbucket-download, bitbucket-tag, azure-git-tag, or azure-artifact")
	}
	setup.SourceProvider = provider
	setup.SourceRepo = strings.TrimSpace(local.Source.Repository)
	setup.SourceRelease = strings.TrimSpace(local.Source.Release)
	setup.SourceAsset = strings.TrimSpace(local.Source.Asset)
	setup.SourceTokenRef = strings.TrimSpace(local.Source.Token)
	setup.SourceEndpoint = strings.TrimSpace(local.Source.Endpoint)
	if provider == "github-release" || provider == "gitlab-release" || provider == "gitea-release" || provider == "bitbucket-download" || provider == "bitbucket-tag" || provider == "azure-git-tag" || provider == "azure-artifact" {
		if setup.SourceRepo == "" || setup.SourceAsset == "" {
			return Setup{}, errors.New("setup: release provider requires source.repository and source.asset")
		}
		if setup.SourceRelease == "" {
			if provider == "azure-git-tag" || provider == "azure-artifact" || provider == "bitbucket-tag" {
				return Setup{}, errors.New("setup: this source provider requires source.release")
			}
			if provider != "bitbucket-download" {
				setup.SourceRelease = "latest"
			}
		} else if provider == "bitbucket-download" {
			return Setup{}, errors.New("setup: bitbucket-download does not accept source.release")
		}
		if provider == "bitbucket-tag" && !strings.HasPrefix(setup.SourceAsset, "/") {
			return Setup{}, errors.New("setup: bitbucket-tag requires source.asset to be an absolute repository path")
		}
		if setup.SourceEndpoint == "" {
			switch provider {
			case "gitlab-release":
				setup.SourceEndpoint = "https://gitlab.com"
			case "gitea-release":
				setup.SourceEndpoint = "https://gitea.com"
			case "bitbucket-download":
				setup.SourceEndpoint = "https://api.bitbucket.org/2.0"
			case "bitbucket-tag":
				setup.SourceEndpoint = "https://api.bitbucket.org/2.0"
			case "azure-git-tag":
				setup.SourceEndpoint = "https://dev.azure.com"
			case "azure-artifact":
				setup.SourceEndpoint = "https://pkgs.dev.azure.com"
			}
		} else {
			parsed, err := url.Parse(setup.SourceEndpoint)
			if err != nil || parsed.User != nil || parsed.Path != "" && parsed.Path != "/" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				return Setup{}, errors.New("setup: source.endpoint must be an absolute HTTP(S) origin without credentials or path")
			}
			if parsed.Scheme == "http" && !loopbackHost(parsed.Hostname()) {
				return Setup{}, errors.New("setup: source.endpoint must use HTTPS unless it targets loopback")
			}
		}
		if setup.SourceTokenRef != "" {
			kind, name, ok := strings.Cut(setup.SourceTokenRef, ":")
			if !ok || kind != "secret" || !validEnvironmentName(name) {
				return Setup{}, errors.New("setup: source.token must be secret:NAME")
			}
			setup.SourceTokenRef = name
		}
	} else if setup.SourceTokenRef != "" {
		return Setup{}, errors.New("setup: source.token is only valid for a release provider")
	} else if setup.SourceURL == "" {
		return Setup{}, errors.New("setup: http source requires source.url")
	}
	digest, err := hex.DecodeString(local.Source.SHA256)
	if err != nil || len(digest) != sha256.Size {
		return Setup{}, errors.New("setup: source.sha256 requires 64 hexadecimal digits")
	}
	setup.SourceSHA256 = hex.EncodeToString(digest)
	return setup, nil
}

func validateResourceMetrics(value *struct {
	Enabled    bool
	IntervalMS int `toml:"interval-ms"`
}, otlpConfig *OTLPConfig) (*ResourceMetricsConfig, error) {
	if value == nil || !value.Enabled {
		return nil, nil
	}
	if otlpConfig == nil {
		return nil, errors.New("setup: observability.resources requires observability.otlp")
	}
	interval := value.IntervalMS
	if interval == 0 {
		interval = 10000
	}
	if interval < 100 {
		return nil, errors.New("setup: observability.resources.interval-ms must be at least 100")
	}
	return &ResourceMetricsConfig{Enabled: true, Interval: time.Duration(interval) * time.Millisecond}, nil
}

func validateOTLP(value *struct {
	Mode         string
	Sinks        []string
	Endpoint     string
	MaxBodyBytes int `toml:"max-body-bytes"`
}) (*OTLPConfig, error) {
	if value == nil {
		return nil, nil
	}
	sinks := make([]string, 0, len(value.Sinks))
	if len(value.Sinks) == 0 && strings.TrimSpace(value.Mode) != "" {
		sinks = append(sinks, strings.ToLower(strings.TrimSpace(value.Mode)))
	} else if len(value.Sinks) > 0 && strings.TrimSpace(value.Mode) != "" {
		return nil, errors.New("setup: observability.otlp.mode cannot be combined with observability.otlp.sinks")
	} else {
		for _, sink := range value.Sinks {
			sinks = append(sinks, strings.ToLower(strings.TrimSpace(sink)))
		}
	}
	if len(sinks) == 0 {
		return nil, errors.New("setup: observability.otlp requires mode or sinks")
	}
	seen := make(map[string]struct{}, len(sinks))
	for _, sink := range sinks {
		if sink != "console" && sink != "external" {
			return nil, errors.New("setup: observability.otlp sinks must be console or external")
		}
		if _, exists := seen[sink]; exists {
			return nil, errors.New("setup: observability.otlp.sinks cannot contain duplicates")
		}
		seen[sink] = struct{}{}
	}
	endpoint := strings.TrimSpace(value.Endpoint)
	hasExternal := false
	for _, sink := range sinks {
		if sink == "external" {
			hasExternal = true
		}
	}
	if hasExternal {
		parsed, err := url.Parse(endpoint)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, errors.New("setup: observability.otlp.endpoint must be an absolute HTTP(S) URL without credentials or fragments")
		}
		if parsed.Path != "" && parsed.Path != "/" {
			return nil, errors.New("setup: observability.otlp.endpoint must be a collector base URL")
		}
		if parsed.Scheme == "http" && !loopbackHost(parsed.Hostname()) {
			return nil, errors.New("setup: observability.otlp.endpoint must use HTTPS unless it targets loopback")
		}
	} else if endpoint != "" {
		return nil, errors.New("setup: observability.otlp.endpoint requires the external sink")
	}
	maxBodyBytes := value.MaxBodyBytes
	if maxBodyBytes == 0 {
		maxBodyBytes = 1 << 20
	}
	if maxBodyBytes < 1 {
		return nil, errors.New("setup: observability.otlp.max-body-bytes must be positive")
	}
	return &OTLPConfig{Sinks: sinks, Endpoint: strings.TrimRight(endpoint, "/"), MaxBodyBytes: maxBodyBytes}, nil
}

func validateCollector(value *struct {
	Command     []string
	SHA256      string
	Endpoint    string
	Readiness   string
	MaxRestarts int `toml:"max-restarts"`
	BackoffMS   int `toml:"backoff-ms"`
}, name string) (*CollectorConfig, error) {
	if value == nil {
		return nil, nil
	}
	if len(value.Command) == 0 || strings.TrimSpace(value.Command[0]) == "" {
		return nil, fmt.Errorf("setup: observability.%s.command requires an executable", name)
	}
	for _, arg := range value.Command {
		if strings.ContainsRune(arg, 0) {
			return nil, fmt.Errorf("setup: observability.%s.command contains a NUL byte", name)
		}
	}
	digest, err := hex.DecodeString(strings.TrimSpace(value.SHA256))
	if err != nil || len(digest) != sha256.Size {
		return nil, fmt.Errorf("setup: observability.%s.sha256 requires 64 hexadecimal digits", name)
	}
	endpoint, err := validateLoopbackEndpoint(value.Endpoint, "observability."+name+".endpoint")
	if err != nil {
		return nil, err
	}
	readiness, err := validateLoopbackEndpoint(value.Readiness, "observability."+name+".readiness")
	if err != nil {
		return nil, err
	}
	maxRestarts := value.MaxRestarts
	if maxRestarts == 0 {
		maxRestarts = 2
	}
	if maxRestarts < 0 || maxRestarts > 10 {
		return nil, fmt.Errorf("setup: observability.%s.max-restarts must be between 0 and 10", name)
	}
	backoff := value.BackoffMS
	if backoff == 0 {
		backoff = 100
	}
	if backoff < 0 || backoff > 60000 {
		return nil, fmt.Errorf("setup: observability.%s.backoff-ms must be between 0 and 60000", name)
	}
	return &CollectorConfig{
		Command:     append([]string{}, value.Command...),
		SHA256:      hex.EncodeToString(digest),
		Endpoint:    endpoint,
		Readiness:   readiness,
		MaxRestarts: maxRestarts,
		Backoff:     time.Duration(backoff) * time.Millisecond,
	}, nil
}

func validateLoopbackEndpoint(value, field string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "http" || parsed.Host == "" || parsed.User != nil || !loopbackHost(parsed.Hostname()) {
		return "", fmt.Errorf("setup: %s must be an HTTP loopback URL without credentials", field)
	}
	return parsed.String(), nil
}

func validateDataConfig(kind, path string, retain *int) (DataConfig, error) {
	kind = strings.TrimSpace(kind)
	path = strings.TrimSpace(path)
	if kind == "" && path == "" {
		return DataConfig{}, nil
	}
	if kind == "" {
		kind = "sqlite"
	}
	if kind != "sqlite" {
		return DataConfig{}, errors.New("setup: data.kind must be sqlite")
	}
	if path == "" || filepath.IsAbs(path) || !filepath.IsLocal(path) {
		return DataConfig{}, errors.New("setup: data.path must be a non-empty relative local path")
	}
	count := 3
	if retain != nil {
		count = *retain
	}
	if count < 1 {
		return DataConfig{}, errors.New("setup: data.retain-backups must be positive")
	}
	return DataConfig{Kind: kind, Path: path, RetainBackups: count}, nil
}

func validateUpdatePolicy(mode string, window *UpdateWindow) (UpdatePolicy, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "manual"
	}
	if mode != "manual" && mode != "prompt" && mode != "automatic" {
		return UpdatePolicy{}, errors.New("setup: update.policy must be manual, prompt, or automatic")
	}
	if mode == "automatic" && window == nil {
		return UpdatePolicy{}, errors.New("setup: update.window is required for automatic policy")
	}
	if window == nil {
		return UpdatePolicy{Mode: mode}, nil
	}
	window.Timezone = strings.TrimSpace(window.Timezone)
	if window.Timezone == "" {
		return UpdatePolicy{}, errors.New("setup: update.window.timezone is required")
	}
	if _, err := time.LoadLocation(window.Timezone); err != nil {
		return UpdatePolicy{}, errors.New("setup: update.window.timezone must be a valid IANA timezone")
	}
	if len(window.Days) == 0 {
		return UpdatePolicy{}, errors.New("setup: update.window.days must not be empty")
	}
	validDays := map[string]bool{"monday": true, "tuesday": true, "wednesday": true, "thursday": true, "friday": true, "saturday": true, "sunday": true}
	seen := make(map[string]bool, len(window.Days))
	for i, day := range window.Days {
		day = strings.ToLower(strings.TrimSpace(day))
		if !validDays[day] || seen[day] {
			return UpdatePolicy{}, fmt.Errorf("setup: update.window.days[%d] must be a unique weekday", i)
		}
		seen[day] = true
		window.Days[i] = day
	}
	window.Start = strings.TrimSpace(window.Start)
	window.End = strings.TrimSpace(window.End)
	if _, err := time.Parse("15:04", window.Start); err != nil {
		return UpdatePolicy{}, errors.New("setup: update.window.start must use HH:MM")
	}
	if _, err := time.Parse("15:04", window.End); err != nil {
		return UpdatePolicy{}, errors.New("setup: update.window.end must use HH:MM")
	}
	if window.Start == window.End {
		return UpdatePolicy{}, errors.New("setup: update.window.start and end must differ")
	}
	return UpdatePolicy{Mode: mode, Window: window}, nil
}

func loopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func decode(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := toml.NewDecoder(f).DisallowUnknownFields().Decode(dst); err != nil {
		// TOML errors can include the offending input, including credentials.
		var syntax *toml.DecodeError
		if errors.As(err, &syntax) {
			line, col := syntax.Position()
			return fmt.Errorf("invalid TOML at %d:%d", line, col)
		}
		return errors.New("cannot decode TOML or unknown field")
	}
	return nil
}
