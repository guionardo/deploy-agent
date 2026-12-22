package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewValidatesServiceSpec(t *testing.T) {
	_, err := New(Spec{Executable: "/bin/deploy-agent"})
	require.ErrorContains(t, err, "name is required")

	_, err = New(Spec{Name: "deploy-agent-demo"})
	require.ErrorContains(t, err, "executable is required")
}
