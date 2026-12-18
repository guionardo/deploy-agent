package main

import (
	"os"

	"github.com/guionardo/deploy-agent/internal/config"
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
	return root
}
