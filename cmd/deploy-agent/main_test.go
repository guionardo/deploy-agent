package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidate(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile("../../" + path)
		require.NoError(t, err)
		return string(b)
	}
	app := read("examples/deploy-agent.toml")
	setup := read("examples/setup.toml")
	_, example, ok := strings.Cut(read("docs/configuration.md"), "```toml\n")
	require.True(t, ok)
	python, _, ok := strings.Cut(example, "```")
	require.True(t, ok)
	for _, tc := range []struct{ name, manifest, local, want string }{
		{"generic", app, setup, ""},
		{"python", python, setup, ""},
		{"version", strings.Replace(app, "= 1", "= 2", 1), setup, "schema-version"},
		{"unknown", app + "secret = \"SENSITIVE\"\n", setup, "manifest:"},
		{"malformed", app, setup + "token = SENSITIVE", "setup:"},
		{"empty command", strings.Replace(app, "\"demo-server\"", "", 1), setup, "process.web.command"},
		{"external health", strings.Replace(python, "/health", "https://example.org", 1), setup, "health.path"},
		{"retention", app, strings.Replace(setup, "= 3", "= 0", 1), "retain-releases"},
		{"swapped", setup, app, "manifest:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			require.NoError(t, os.WriteFile("deploy-agent.toml", []byte(tc.manifest), 0600))
			require.NoError(t, os.WriteFile("setup.toml", []byte(tc.local), 0600))
			cmd := rootCommand()
			var output bytes.Buffer
			cmd.SetOut(&output)
			cmd.SetErr(&output)
			cmd.SetArgs([]string{"validate"})
			err := cmd.Execute()
			require.NotContains(t, output.String(), "SENSITIVE")
			if tc.want == "" {
				require.NoError(t, err)
				require.Contains(t, output.String(), "are valid")
				return
			}
			require.ErrorContains(t, err, tc.want)
		})
	}
}
