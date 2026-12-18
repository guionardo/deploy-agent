package main

import (
	"errors"
	"os"

	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/guionardo/deploy-agent/internal/release"
	"github.com/spf13/cobra"
)

func main() {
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
	for _, name := range []string{"status", "reconcile"} {
		var local, artifact string
		cmd := &cobra.Command{
			Use: name, Short: "Check whether the pinned artifact is staged",
			Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				if name == "reconcile" && artifact == "" {
					return errors.New("--artifact is required")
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
			cmd.Short = "Verify and stage a pinned local artifact without activating it"
			cmd.Flags().StringVar(&artifact, "artifact", "", "local artifact file")
		}
		root.AddCommand(cmd)
	}
	return root
}
