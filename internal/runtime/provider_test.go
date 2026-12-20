package runtime

import (
	"testing"

	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/stretchr/testify/require"
)

func TestCommandSupportsProviders(t *testing.T) {
	command, err := Command(config.Manifest{Provider: "generic", Command: []string{"server"}})
	require.NoError(t, err)
	require.Equal(t, []string{"server"}, command)

	command, err = Command(config.Manifest{Provider: "python-uv", Command: []string{"uv", "run", "gunicorn"}})
	require.NoError(t, err)
	require.Equal(t, []string{"uv", "run", "gunicorn"}, command)
}

func TestCommandRejectsUnsupportedProvider(t *testing.T) {
	_, err := Command(config.Manifest{Provider: "ruby", Command: []string{"ruby"}})
	require.ErrorContains(t, err, "unsupported provider")
}

func TestCommandRejectsInvalidPythonUVCommand(t *testing.T) {
	_, err := Command(config.Manifest{Provider: "python-uv", Command: []string{"gunicorn"}})
	require.ErrorContains(t, err, "must start with uv")
}
