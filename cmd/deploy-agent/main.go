package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	adminservice "github.com/guionardo/deploy-agent/internal/admin"
	"github.com/guionardo/deploy-agent/internal/config"
	recoverydata "github.com/guionardo/deploy-agent/internal/data"
	"github.com/guionardo/deploy-agent/internal/lifecycle"
	"github.com/guionardo/deploy-agent/internal/proxy"
	"github.com/guionardo/deploy-agent/internal/release"
	nativeservice "github.com/guionardo/deploy-agent/internal/service"
	"github.com/guionardo/deploy-agent/internal/setupstore"
	"github.com/guionardo/deploy-agent/internal/setupwizard"
	platformservice "github.com/kardianos/service"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func main() {
	if !platformservice.Interactive() {
		if err := runAsNativeService(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := rootCommand().Execute(); err != nil {
		os.Exit(1)
	}
}

func rootCommand() *cobra.Command {
	root := &cobra.Command{Use: "deploy-agent", Short: "Manage one application setup", SilenceUsage: true}
	root.SetOut(os.Stdout)
	root.CompletionOptions.DisableDefaultCmd = true
	var manifest, setup string
	validate := &cobra.Command{
		Use: "validate", Short: "Check the application manifest and local setup without running the application",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := config.Validate(manifest, setup); err != nil {
				return err
			}
			cmd.Print("Manifest and setup are valid.\n")
			return nil
		},
	}
	validate.Flags().StringVar(&manifest, "manifest", "deploy-agent.toml", "application manifest file")
	validate.Flags().StringVar(&setup, "setup", "setup.toml", "local setup file")
	root.AddCommand(validate)
	root.AddCommand(setupCommand())
	root.AddCommand(tuiCommand())
	root.AddCommand(environmentCommand(), secretCommand())
	root.AddCommand(dataCommand())
	root.AddCommand(updateCommand())
	root.AddCommand(adminCommand())
	root.AddCommand(serviceCommand())
	root.AddCommand(proxyCommand())
	root.AddCommand(serveCommand(), prepareCommand(), releaseCommand(), fetchCommand())
	for _, name := range []string{"status", "reconcile"} {
		var local, artifact string
		var watch bool
		var discover bool
		var interval time.Duration
		cmd := &cobra.Command{
			Use: name, Short: "Check whether the pinned artifact is staged",
			Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				if name == "reconcile" {
					if watch && interval < time.Second {
						return errors.New("--interval must be at least 1s")
					}
					if discover && artifact != "" {
						return errors.New("--discover cannot be combined with --artifact")
					}
					if discover {
						for {
							result, err := release.DiscoverConfiguredWithStatus(cmd.Context(), local)
							if err != nil {
								status := release.DiscoveryStatusFromError(err)
								_ = lifecycle.RecordDiscovery(cmd.Context(), local, string(status), "", "failure")
								if !watch {
									return fmt.Errorf("discovery %s: %w", status, err)
								}
								fmt.Fprintf(cmd.ErrOrStderr(), "discovery %s: %v\n", status, err)
							} else {
								id, err := result.Candidate.ID()
								if err != nil {
									return err
								}
								if err := lifecycle.RecordDiscovery(cmd.Context(), local, string(result.Status), id, "success"); err != nil {
									return fmt.Errorf("discovery: record event: %w", err)
								}
								setup, err := config.LoadSetupConfig(local)
								if err != nil {
									return err
								}
								approved, err := release.CandidateApproved(local)
								if err != nil {
									return err
								}
								decision := setup.Update.InstallationDecision(time.Now(), approved)
								cmd.Printf("discovered status=%s policy=%s %s release=%s digest=%s\n", result.Status, decision, id, result.Candidate.Release, result.Candidate.Digest)
							}
							if !watch {
								return nil
							}
							timer := time.NewTimer(interval)
							select {
							case <-cmd.Context().Done():
								if !timer.Stop() {
									<-timer.C
								}
								return nil
							case <-timer.C:
							}
						}
					}
					if watch && artifact != "" {
						return errors.New("--watch cannot be combined with --artifact")
					}
					for {
						state, err := reconcileOnce(cmd, local, artifact)
						if err != nil {
							if !watch {
								return err
							}
							fmt.Fprintf(cmd.ErrOrStderr(), "reconcile: %v\n", err)
						} else {
							cmd.Println(state)
						}
						if !watch {
							return nil
						}
						timer := time.NewTimer(interval)
						select {
						case <-cmd.Context().Done():
							if !timer.Stop() {
								<-timer.C
							}
							return nil
						case <-timer.C:
						}
					}
				}
				state, err := release.Check(local, artifact)
				if err != nil {
					return err
				}
				cmd.Println(state)
				return nil
			},
		}
		cmd.Flags().StringVar(&local, "setup", "setup.toml", "local setup file")
		if name == "reconcile" {
			cmd.Short = "Verify, discover, or stage a pinned local artifact without activating it"
			cmd.Flags().StringVar(&artifact, "artifact", "", "local artifact file; omit when setup.source.url is configured")
			cmd.Flags().BoolVar(&discover, "discover", false, "discover and persist the configured release candidate without downloading or activating it")
			cmd.Flags().BoolVar(&watch, "watch", false, "repeat configured-source reconciliation until interrupted")
			cmd.Flags().DurationVar(&interval, "interval", 5*time.Minute, "delay between --watch reconciliations")
		}
		root.AddCommand(cmd)
	}
	return root
}

func dataCommand() *cobra.Command {
	var setup string
	var backupPath string
	var confirm bool
	command := &cobra.Command{Use: "data", Short: "Back up or restore configured persistent application data"}
	backup := &cobra.Command{
		Use: "backup", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			record, err := recoverydata.Backup(cmd.Context(), setup)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), record.Path)
			return nil
		},
	}
	restore := &cobra.Command{
		Use: "restore", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if backupPath == "" {
				return errors.New("data restore: --backup is required")
			}
			if !confirm {
				return errors.New("data restore: pass --yes to confirm replacing configured application data")
			}
			return recoverydata.Restore(cmd.Context(), setup, backupPath, true)
		},
	}
	restore.Flags().StringVar(&backupPath, "backup", "", "backup file created by data backup")
	restore.Flags().BoolVar(&confirm, "yes", false, "confirm replacement of configured application data")
	backup.Flags().StringVar(&setup, "setup", "setup.toml", "local setup file")
	restore.Flags().StringVar(&setup, "setup", "setup.toml", "local setup file")
	command.AddCommand(backup, restore)
	return command
}

type nativeServiceProgram struct {
	cancel context.CancelFunc
	done   chan error
}

func (p *nativeServiceProgram) Start(platformservice.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.done = make(chan error, 1)
	go func() { p.done <- rootCommand().ExecuteContext(ctx) }()
	return nil
}

func (p *nativeServiceProgram) Stop(platformservice.Service) error {
	p.cancel()
	select {
	case err := <-p.done:
		return err
	case <-time.After(10 * time.Second):
		return errors.New("service: application did not stop within 10s")
	}
}

func runAsNativeService() error {
	program := &nativeServiceProgram{}
	service, err := platformservice.New(program, &platformservice.Config{Name: "deploy-agent"})
	if err != nil {
		return fmt.Errorf("service: initialize: %w", err)
	}
	return service.Run()
}

func setupCommand() *cobra.Command {
	var manifestPath, setupPath string
	command := &cobra.Command{
		Use:   "setup",
		Short: "Create an application manifest and local setup with an interactive wizard",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
				return errors.New("setup: interactive wizard requires a terminal")
			}
			values := setupwizard.Values{RuntimeProvider: "generic", SourceProvider: "none"}
			if err := huh.NewForm(
				huh.NewGroup(
					huh.NewInput().Title("Application name").Value(&values.ApplicationName).Validate(requiredField("application name")),
					huh.NewSelect[string]().Title("Runtime provider").Options(
						huh.NewOption("Generic executable", "generic"),
						huh.NewOption("Python with uv", "python-uv"),
					).Value(&values.RuntimeProvider),
					huh.NewInput().Title("Web executable").Description("Executable used to start the web process").Value(&values.Command).Validate(requiredField("web executable")),
					huh.NewText().Title("Web arguments").Description("Optional; enter one argument per line").Value(&values.Arguments),
					huh.NewText().Title("Environment references").Description("Optional; NAME=env:NAME or NAME=secret:NAME, one per line").Value(&values.Environment),
					huh.NewInput().Title("Setup name").Description("Leave empty to use the application name").Value(&values.SetupName),
				),
			).Run(); err != nil {
				return err
			}
			if values.SetupName == "" {
				values.SetupName = values.ApplicationName
			}
			if err := huh.NewForm(
				huh.NewGroup(
					huh.NewSelect[string]().Title("Release source").Options(
						huh.NewOption("Local artifact only", "none"),
						huh.NewOption("HTTP download", "http"),
						huh.NewOption("GitHub Release", "github-release"),
						huh.NewOption("GitLab Release", "gitlab-release"),
						huh.NewOption("Gitea Release", "gitea-release"),
						huh.NewOption("Bitbucket download", "bitbucket-download"),
						huh.NewOption("Bitbucket tag", "bitbucket-tag"),
						huh.NewOption("Azure Repos tag", "azure-git-tag"),
						huh.NewOption("Azure Artifacts", "azure-artifact"),
					).Value(&values.SourceProvider),
				),
			).Run(); err != nil {
				return err
			}
			if values.SourceProvider != "none" {
				if err := runSourceForm(&values); err != nil {
					return err
				}
			}
			createFiles := false
			if err := huh.NewForm(huh.NewGroup(
				huh.NewNote().Title("Review setup").Description(setupwizard.Summary(values)),
				huh.NewConfirm().Title("Create these files?").Affirmative("Create files").Negative("Cancel").Value(&createFiles),
			)).RunWithContext(cmd.Context()); err != nil {
				return err
			}
			if !createFiles {
				cmd.Println("Setup canceled; no files were created.")
				return nil
			}
			if err := setupwizard.Write(manifestPath, setupPath, values); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created %s and %s\n", manifestPath, setupPath)
			return nil
		},
	}
	command.Flags().StringVar(&manifestPath, "manifest", "deploy-agent.toml", "application manifest file to create")
	command.Flags().StringVar(&setupPath, "setup", "setup.toml", "local setup file to create")
	return command
}

func runSourceForm(values *setupwizard.Values) error {
	fields := []huh.Field{
		huh.NewInput().Title("Artifact URL").Description("Required for HTTP downloads").Value(&values.SourceURL),
		huh.NewInput().Title("Repository").Description("owner/repository or provider-specific repository").Value(&values.Repository),
		huh.NewInput().Title("Release or tag").Value(&values.Release),
		huh.NewInput().Title("Asset").Value(&values.Asset),
		huh.NewInput().Title("Trusted SHA-256 digest").Value(&values.SHA256),
		huh.NewInput().Title("Provider endpoint").Description("Optional origin for GitLab, Gitea, Bitbucket or Azure").Value(&values.Endpoint),
		huh.NewInput().Title("Token secret name").Description("Optional existing secret name, without the secret: prefix").Value(&values.TokenRef),
	}
	return huh.NewForm(huh.NewGroup(fields...)).Run()
}

func requiredField(name string) func(string) error {
	return func(value string) error {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", name)
		}
		return nil
	}
}

func tuiCommand() *cobra.Command {
	var setupPath string
	command := &cobra.Command{
		Use:   "tui",
		Short: "Open the interactive setup status dashboard",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
				return errors.New("tui: interactive dashboard requires a terminal")
			}
			admin := adminservice.New(setupPath)
			for {
				summary, err := setupStatus(setupPath)
				if err != nil {
					return err
				}
				action := "exit"
				if err := huh.NewForm(huh.NewGroup(
					huh.NewNote().Title("Deploy Agent status").Description(summary),
					huh.NewSelect[string]().Title("Action").Options(
						huh.NewOption("Reconcile configured source", "reconcile"),
						huh.NewOption("Show candidate authorization", "update-status"),
						huh.NewOption("Approve current candidate", "update-approve"),
						huh.NewOption("Reject current candidate", "update-reject"),
						huh.NewOption("Refresh status", "refresh"),
						huh.NewOption("List environment values", "env-list"),
						huh.NewOption("Set environment value", "env-set"),
						huh.NewOption("Remove environment value", "env-unset"),
						huh.NewOption("List secret names", "secret-list"),
						huh.NewOption("Set secret", "secret-set"),
						huh.NewOption("Remove secret", "secret-unset"),
						huh.NewOption("Exit", "exit"),
					).Value(&action),
				)).RunWithContext(cmd.Context()); err != nil {
					return err
				}
				switch action {
				case "reconcile":
					state, err := release.ReconcileConfigured(cmd.Context(), setupPath)
					if err != nil {
						return err
					}
					fmt.Fprintf(cmd.OutOrStdout(), "Reconciled: %s\n", state)
				case "update-status":
					status, err := admin.Status()
					if err != nil {
						if errors.Is(err, os.ErrNotExist) {
							fmt.Fprintln(cmd.OutOrStdout(), "Candidate: none")
							continue
						}
						return err
					}
					fmt.Fprintf(cmd.OutOrStdout(), "Candidate: %s release=%s authorization=%s\n", status.Candidate, status.Release, status.Authorization)
				case "update-approve", "update-reject":
					actionName := strings.TrimPrefix(action, "update-")
					authorization, err := admin.Authorize(actionName)
					if err != nil {
						return err
					}
					fmt.Fprintf(cmd.OutOrStdout(), "Candidate %s: %s\n", actionName, authorization.Candidate)
				case "env-list":
					if err := displayEnvironment(cmd, admin); err != nil {
						return err
					}
				case "env-set":
					if err := editEnvironment(cmd.Context(), admin, false); err != nil {
						return err
					}
				case "env-unset":
					if err := editEnvironment(cmd.Context(), admin, true); err != nil {
						return err
					}
				case "secret-list":
					if err := displaySecrets(cmd, admin); err != nil {
						return err
					}
				case "secret-set":
					if err := editSecret(cmd.Context(), admin, false); err != nil {
						return err
					}
				case "secret-unset":
					if err := editSecret(cmd.Context(), admin, true); err != nil {
						return err
					}
				case "exit":
					return nil
				}
			}
		},
	}
	command.Flags().StringVar(&setupPath, "setup", "setup.toml", "local setup file")
	return command
}

func displayEnvironment(cmd *cobra.Command, admin *adminservice.Service) error {
	values, err := admin.EnvList()
	if err != nil {
		return err
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(cmd.OutOrStdout(), "%s=%s\n", name, values[name])
	}
	return nil
}

func displaySecrets(cmd *cobra.Command, admin *adminservice.Service) error {
	names, err := admin.SecretList()
	if err != nil {
		return err
	}
	for _, name := range names {
		fmt.Fprintln(cmd.OutOrStdout(), name)
	}
	return nil
}

func editEnvironment(ctx context.Context, admin *adminservice.Service, unset bool) error {
	name, value := "", ""
	fields := []huh.Field{huh.NewInput().Title("Environment name").Value(&name)}
	if !unset {
		fields = append(fields, huh.NewInput().Title("Environment value").Value(&value))
	}
	if err := huh.NewForm(huh.NewGroup(fields...)).RunWithContext(ctx); err != nil {
		return err
	}
	if unset {
		return admin.EnvUnset(name)
	}
	return admin.EnvSet(name, value)
}

func editSecret(ctx context.Context, admin *adminservice.Service, unset bool) error {
	name, value := "", ""
	fields := []huh.Field{huh.NewInput().Title("Secret name").Value(&name)}
	if !unset {
		fields = append(fields, huh.NewInput().Title("Secret value").EchoMode(huh.EchoModePassword).Value(&value))
	}
	if err := huh.NewForm(huh.NewGroup(fields...)).RunWithContext(ctx); err != nil {
		return err
	}
	if unset {
		return admin.SecretUnset(name)
	}
	return admin.SecretSet(name, value)
}

func setupStatus(setupPath string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	releaseStatus := "no release pin configured"
	if setup.SourceSHA256 != "" {
		releaseStatus, err = release.Check(setupPath, "")
		if err != nil {
			return "", err
		}
	}
	prepared, err := release.List(setupPath)
	if err != nil {
		return "", err
	}
	active := "none"
	for _, item := range prepared {
		if item.Active {
			active = item.Digest
			break
		}
	}
	candidateStatus := "none"
	if candidate, candidateErr := release.LoadCandidate(setupPath); candidateErr == nil {
		id, idErr := candidate.ID()
		if idErr != nil {
			return "", idErr
		}
		action := "none"
		if authorization, authErr := release.LoadCandidateAuthorization(setupPath); authErr == nil && authorization.Candidate == id {
			action = authorization.Action
		} else if authErr != nil && !errors.Is(authErr, os.ErrNotExist) {
			return "", authErr
		}
		approved, approvedErr := release.CandidateApproved(setupPath)
		if approvedErr != nil {
			return "", approvedErr
		}
		decision := setup.Update.InstallationDecision(time.Now(), approved)
		candidateStatus = fmt.Sprintf("%s release=%s authorization=%s policy=%s", id, candidate.Release, action, decision)
	} else if !errors.Is(candidateErr, os.ErrNotExist) {
		return "", candidateErr
	}
	return fmt.Sprintf("Setup: %s\nSource: %s\nRelease: %s\nPrepared releases: %d\nActive release: %s\nCandidate: %s", setup.Name, setup.SourceProvider, releaseStatus, len(prepared), active, candidateStatus), nil
}

func reconcileOnce(cmd *cobra.Command, setupPath, artifact string) (string, error) {
	if artifact != "" {
		return release.Check(setupPath, artifact)
	}
	localSetup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	if localSetup.SourceURL == "" && localSetup.SourceProvider == "" {
		return "", errors.New("--artifact is required unless a source provider is configured")
	}
	return release.ReconcileConfigured(cmd.Context(), setupPath)
}

func fetchCommand() *cobra.Command {
	var setup, sourceURL string
	command := &cobra.Command{
		Use:   "fetch",
		Short: "Download and stage a verified artifact from an HTTP(S) source",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			state, err := release.Fetch(cmd.Context(), setup, sourceURL)
			if err != nil {
				return err
			}
			cmd.Println(state)
			return nil
		},
	}
	command.Flags().StringVar(&setup, "setup", "setup.toml", "local setup file")
	command.Flags().StringVar(&sourceURL, "url", "", "artifact URL")
	_ = command.MarkFlagRequired("url")
	return command
}

func prepareCommand() *cobra.Command {
	var setup string
	command := &cobra.Command{
		Use:   "prepare",
		Short: "Extract a verified staged artifact without activating it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			destination, err := release.Prepare(setup)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "prepared %s\n", destination)
			return nil
		},
	}
	command.Flags().StringVar(&setup, "setup", "setup.toml", "local setup file")
	return command
}

func releaseCommand() *cobra.Command {
	var setup string
	command := &cobra.Command{Use: "release", Short: "Inspect prepared releases"}
	list := &cobra.Command{
		Use:  "list",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			releases, err := release.List(setup)
			if err != nil {
				return err
			}
			for _, item := range releases {
				label := "retained"
				if item.Active {
					label = "active"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s %s %s\n", label, item.Digest, item.Path)
			}
			return nil
		},
	}
	list.Flags().StringVar(&setup, "setup", "setup.toml", "local setup file")
	command.AddCommand(list)
	return command
}

func proxyCommand() *cobra.Command {
	var manifestPath, listenAddress, backendAddress string
	command := &cobra.Command{
		Use:   "proxy",
		Short: "Serve the lifecycle-aware HTTP proxy",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			manifest, err := config.LoadManifest(manifestPath)
			if err != nil {
				return err
			}
			backend, err := url.Parse(backendAddress)
			if err != nil || backend.Scheme == "" || backend.Host == "" || backend.User != nil {
				return errors.New("proxy: --backend must be an absolute URL without credentials")
			}
			server := &http.Server{Addr: listenAddress}
			forwarder := newProxy(manifest)
			if err := forwarder.Switch(backend); err != nil {
				return err
			}
			server.Handler = forwarder
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			errorsCh := make(chan error, 1)
			go func() { errorsCh <- server.ListenAndServe() }()
			select {
			case <-ctx.Done():
				shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = server.Shutdown(shutdown)
				return nil
			case err := <-errorsCh:
				if errors.Is(err, http.ErrServerClosed) {
					return nil
				}
				return err
			}
		},
	}
	command.Flags().StringVar(&manifestPath, "manifest", "deploy-agent.toml", "application manifest file")
	command.Flags().StringVar(&listenAddress, "listen", "127.0.0.1:8080", "proxy listen address")
	command.Flags().StringVar(&backendAddress, "backend", "", "backend URL")
	_ = command.MarkFlagRequired("backend")
	return command
}
func serveCommand() *cobra.Command {
	var manifestPath, releaseDir, setupPath, listenAddress, backendAddress string
	var active bool
	var port int
	var baseEnv []string
	command := &cobra.Command{
		Use:   "serve",
		Short: "Run the application with lifecycle-aware proxying",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			resolvedManifest, err := resolveReleaseManifest(manifestPath, releaseDir, setupPath, cmd.Flags().Changed("manifest"), active)
			if err != nil {
				return err
			}
			manifestPath = resolvedManifest
			manifest, err := config.LoadManifest(manifestPath)
			if err != nil {
				return err
			}
			portRequested := cmd.Flags().Changed("port")
			if backendAddress == "" {
				if !portRequested || port < 0 || port > 65535 {
					return errors.New("serve: provide --backend or a valid --port")
				}
				if port == 0 {
					port, err = selectLoopbackPort()
					if err != nil {
						return err
					}
				}
				backendAddress = fmt.Sprintf("http://127.0.0.1:%d", port)
				if manifest.HealthPath != "" {
					backendAddress += manifest.HealthPath
				}
				baseEnv = append(baseEnv, fmt.Sprintf("PORT=%d", port))
			} else if portRequested {
				return errors.New("serve: --backend and --port are mutually exclusive")
			}
			backend, err := url.Parse(backendAddress)
			if err != nil || backend.Scheme == "" || backend.Host == "" || backend.User != nil {
				return errors.New("serve: --backend must be an absolute URL without credentials")
			}
			manager, err := lifecycle.New(setupPath)
			if err != nil {
				return err
			}
			forwarder := newProxy(manifest)
			manager.AttachProxy(forwarder)
			listener, err := net.Listen("tcp", listenAddress)
			if err != nil {
				return err
			}
			server := &http.Server{Handler: forwarder}
			serverErrors := make(chan error, 1)
			go func() { serverErrors <- server.Serve(listener) }()
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			defer func() { _ = manager.Close(context.Background()) }()
			if err := manager.Reconcile(ctx, manifestPath, setupPath, baseEnv, backendAddress); err != nil {
				_ = server.Shutdown(context.Background())
				return err
			}
			if releaseDir != "" {
				if err := release.Activate(setupPath, releaseDir); err != nil {
					_ = manager.Stop(context.Background())
					_ = server.Shutdown(context.Background())
					return err
				}
			}
			monitorErrors := make(chan error, 1)
			go func() {
				monitorErrors <- manager.Monitor(ctx, manifestPath, setupPath, baseEnv, backendAddress, lifecycle.RestartPolicy{
					MaxAttempts: manifest.Restart.MaxAttempts,
					Backoff:     time.Duration(manifest.Restart.BackoffMS) * time.Millisecond,
				})
			}()
			select {
			case <-ctx.Done():
				shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = manager.Stop(shutdown)
				_ = server.Shutdown(shutdown)
				return nil
			case err := <-monitorErrors:
				_ = server.Shutdown(context.Background())
				return err
			case err := <-serverErrors:
				_ = manager.Stop(context.Background())
				if errors.Is(err, http.ErrServerClosed) {
					return nil
				}
				return err
			}
		},
	}
	command.Flags().StringVar(&manifestPath, "manifest", "deploy-agent.toml", "application manifest file")
	command.Flags().StringVar(&releaseDir, "release", "", "prepared release directory containing deploy-agent.toml")
	command.Flags().BoolVar(&active, "active", false, "serve the last release activated by this setup")
	command.Flags().StringVar(&setupPath, "setup", "setup.toml", "local setup file")
	command.Flags().StringVar(&listenAddress, "listen", "127.0.0.1:8080", "proxy listen address")
	command.Flags().StringVar(&backendAddress, "backend", "", "application readiness and backend URL")
	command.Flags().IntVar(&port, "port", 0, "loopback application port; injects PORT into the process")
	command.Flags().StringArrayVar(&baseEnv, "env", nil, "explicit base environment entry NAME=VALUE (repeatable)")
	return command
}

func selectLoopbackPort() (int, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("serve: select loopback port: %w", err)
	}
	defer listener.Close()
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok || address.Port < 1 || address.Port > 65535 {
		return 0, errors.New("serve: selected loopback port is invalid")
	}
	return address.Port, nil
}
func resolveReleaseManifest(manifestPath, releaseDir, setupPath string, manifestChanged, active bool) (string, error) {
	if active {
		if manifestChanged || releaseDir != "" {
			return "", errors.New("serve: --active cannot be combined with --manifest or --release")
		}
		return release.ActiveManifest(setupPath)
	}
	if releaseDir == "" {
		return manifestPath, nil
	}
	if manifestChanged {
		return "", errors.New("serve: --manifest and --release are mutually exclusive")
	}
	return release.PreparedManifest(setupPath, releaseDir)
}

func newProxy(manifest config.Manifest) *proxy.Proxy {
	return proxy.NewWithRetry(nil, proxy.RetryPolicy{
		MaxAttempts: manifest.ProxyRetry.MaxAttempts,
		Backoff:     time.Duration(manifest.ProxyRetry.BackoffMS) * time.Millisecond,
		MaxBackoff:  time.Duration(manifest.ProxyRetry.MaxBackoffMS) * time.Millisecond,
	})
}
func environmentCommand() *cobra.Command {
	var setup string
	env := &cobra.Command{Use: "env", Short: "Manage setup environment values"}
	list := &cobra.Command{
		Use: "list", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			values, err := setupstore.EnvList(setup)
			if err != nil {
				return err
			}
			names := make([]string, 0, len(values))
			for name := range values {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				fmt.Fprintf(cmd.OutOrStdout(), "%s=%s\n", name, values[name])
			}
			return nil
		},
	}
	set := &cobra.Command{
		Use: "set NAME VALUE", Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			return setupstore.EnvSet(setup, args[0], args[1])
		},
	}
	unset := &cobra.Command{
		Use: "unset NAME", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return setupstore.EnvUnset(setup, args[0])
		},
	}
	for _, cmd := range []*cobra.Command{list, set, unset} {
		cmd.Flags().StringVar(&setup, "setup", "setup.toml", "local setup file")
		env.AddCommand(cmd)
	}
	return env
}

func secretCommand() *cobra.Command {
	var setup string
	secret := &cobra.Command{Use: "secret", Short: "Manage setup secrets without displaying their values"}
	list := &cobra.Command{
		Use: "list", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			names, err := setupstore.SecretList(setup)
			if err != nil {
				return err
			}
			for _, name := range names {
				fmt.Fprintln(cmd.OutOrStdout(), name)
			}
			return nil
		},
	}
	var prompt bool
	set := &cobra.Command{
		Use: "set NAME", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			value, err := secretInput(cmd, prompt)
			if err != nil {
				return err
			}
			return setupstore.SecretSet(setup, args[0], value)
		},
	}
	set.Flags().BoolVar(&prompt, "prompt", false, "read the secret from a masked terminal prompt")
	unset := &cobra.Command{
		Use: "unset NAME", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return setupstore.SecretUnset(setup, args[0])
		},
	}
	for _, cmd := range []*cobra.Command{list, set, unset} {
		cmd.Flags().StringVar(&setup, "setup", "setup.toml", "local setup file")
		secret.AddCommand(cmd)
	}
	return secret
}

func updateCommand() *cobra.Command {
	var setupPath string
	update := &cobra.Command{Use: "update", Short: "Approve or reject the current release candidate"}
	update.AddCommand(&cobra.Command{
		Use:  "status",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			candidate, err := release.LoadCandidate(setupPath)
			if errors.Is(err, os.ErrNotExist) {
				cmd.Println("candidate: none")
				return nil
			}
			if err != nil {
				return err
			}
			id, err := candidate.ID()
			if err != nil {
				return err
			}
			action := "none"
			if authorization, authErr := release.LoadCandidateAuthorization(setupPath); authErr == nil && authorization.Candidate == id {
				action = authorization.Action
			} else if authErr != nil && !errors.Is(authErr, os.ErrNotExist) {
				return authErr
			}
			cmd.Printf("candidate=%s release=%s authorization=%s\n", id, candidate.Release, action)
			return nil
		},
	})
	for _, action := range []string{"approve", "reject"} {
		name := action
		update.AddCommand(&cobra.Command{
			Use:  name,
			Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				authorization, err := release.SetCandidateAuthorization(setupPath, name)
				if err != nil {
					return err
				}
				if err := lifecycle.RecordAdministrative(cmd.Context(), setupPath, "release_candidate_"+name, authorization.Candidate, "success"); err != nil {
					return fmt.Errorf("update: record event: %w", err)
				}
				cmd.Printf("%s candidate=%s\n", name, authorization.Candidate)
				return nil
			},
		})
	}
	update.PersistentFlags().StringVar(&setupPath, "setup", "setup.toml", "local setup file")
	return update
}

func adminCommand() *cobra.Command {
	var setupPath, listen, tokenFile string
	admin := &cobra.Command{Use: "admin", Short: "Run the authenticated local administration service"}
	serve := &cobra.Command{
		Use:  "serve",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(tokenFile) == "" {
				return errors.New("admin serve: --token-file is required")
			}
			data, err := os.ReadFile(tokenFile)
			if err != nil {
				return errors.New("admin serve: read token file")
			}
			token := strings.TrimSpace(string(data))
			if token == "" {
				return errors.New("admin serve: token file is empty")
			}
			server := &http.Server{Addr: listen, Handler: adminservice.New(setupPath).Handler(token)}
			go func() {
				<-cmd.Context().Done()
				_ = server.Shutdown(context.Background())
			}()
			if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("admin serve: %w", err)
			}
			return nil
		},
	}
	serve.Flags().StringVar(&setupPath, "setup", "setup.toml", "local setup file")
	serve.Flags().StringVar(&listen, "listen", "127.0.0.1:8765", "loopback listen address")
	serve.Flags().StringVar(&tokenFile, "token-file", "", "file containing the bearer token")
	admin.AddCommand(serve)
	return admin
}

func serviceCommand() *cobra.Command {
	var setupPath, listen string
	var port int
	var userService bool
	var userName string
	command := &cobra.Command{Use: "service", Short: "Install and control the native host service"}
	install := &cobra.Command{
		Use:  "install",
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			value, err := nativeService(setupPath, listen, port, userService, userName)
			if err != nil {
				return err
			}
			return value.Install()
		},
	}
	for _, action := range []string{"start", "stop", "restart", "uninstall"} {
		name := action
		command.AddCommand(&cobra.Command{
			Use:  name,
			Args: cobra.NoArgs,
			RunE: func(_ *cobra.Command, _ []string) error {
				value, err := nativeService(setupPath, "", 0, false, "")
				if err != nil {
					return err
				}
				switch name {
				case "start":
					return value.Start()
				case "stop":
					return value.Stop()
				case "restart":
					return value.Restart()
				case "uninstall":
					return value.Uninstall()
				default:
					return fmt.Errorf("service: unsupported action %q", name)
				}
			},
		})
	}
	for _, child := range command.Commands() {
		child.Flags().StringVar(&setupPath, "setup", "setup.toml", "local setup file")
	}
	install.Flags().StringVar(&listen, "listen", "127.0.0.1:8080", "proxy listen address")
	install.Flags().IntVar(&port, "port", 0, "loopback application port; zero selects one at startup")
	install.Flags().BoolVar(&userService, "user", false, "install for the current user instead of the system")
	install.Flags().StringVar(&userName, "user-name", "", "service account name")
	return command
}

func nativeService(setupPath, listen string, port int, userService bool, userName string) (*nativeservice.Adapter, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return nil, err
	}
	absSetup, err := filepath.Abs(setupPath)
	if err != nil {
		return nil, fmt.Errorf("service: setup path: %w", err)
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("service: executable: %w", err)
	}
	if port < 0 || port > 65535 {
		return nil, errors.New("service: port must be between 0 and 65535")
	}
	if listen == "" {
		listen = "127.0.0.1:8080"
	}
	return nativeservice.New(nativeservice.Spec{
		Name:             "deploy-agent-" + setup.Name,
		DisplayName:      "Deploy Agent - " + setup.Name,
		Description:      "Deploy Agent application service for " + setup.Name,
		Executable:       executable,
		Arguments:        []string{"serve", "--setup", absSetup, "--active", "--listen", listen, "--port", strconv.Itoa(port)},
		WorkingDirectory: filepath.Dir(absSetup),
		UserService:      userService,
		UserName:         userName,
	})
}

func secretInput(cmd *cobra.Command, prompt bool) (string, error) {
	if prompt {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return "", errors.New("secret prompt requires a terminal")
		}
		value, err := term.ReadPassword(int(os.Stdin.Fd()))
		if err != nil {
			return "", errors.New("read secret prompt")
		}
		fmt.Fprintln(cmd.ErrOrStderr())
		return string(value), nil
	}
	value, err := io.ReadAll(bufio.NewReader(cmd.InOrStdin()))
	if err != nil {
		return "", errors.New("read secret input")
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(value), "\n"), "\r"), nil
}
