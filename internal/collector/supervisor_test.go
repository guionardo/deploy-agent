package collector

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVerifyExecutableRejectsDigestMismatch(t *testing.T) {
	executable, err := filepath.Abs(os.Args[0])
	require.NoError(t, err)
	require.ErrorContains(t, verifyExecutable([]string{executable}, hex.EncodeToString(make([]byte, sha256.Size))), "digest mismatch")
}

func TestVerifyExecutableAcceptsMatchingDigest(t *testing.T) {
	executable, err := filepath.Abs(os.Args[0])
	require.NoError(t, err)
	data, err := os.ReadFile(executable)
	require.NoError(t, err)
	digest := sha256.Sum256(data)
	require.NoError(t, verifyExecutable([]string{executable}, hex.EncodeToString(digest[:])))
}
