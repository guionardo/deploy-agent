package admin

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/guionardo/deploy-agent/internal/release"
	"github.com/stretchr/testify/require"
)

func now() time.Time { return time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC) }

func TestHandlerAuthenticatesAndHidesSecretValues(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n[update]\npolicy='prompt'\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "unused"), nil, 0600))
	service := New(setup)
	server := httptest.NewServer(service.Handler("token"))
	defer server.Close()

	request, err := http.NewRequest(http.MethodGet, server.URL+"/v1/status", nil)
	require.NoError(t, err)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, response.StatusCode)
	require.NoError(t, response.Body.Close())

	request, err = http.NewRequest(http.MethodGet, server.URL+"/v1/secrets", nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer token")
	response, err = http.DefaultClient.Do(request)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.NoError(t, response.Body.Close())

	request, err = http.NewRequest(http.MethodPut, server.URL+"/v1/env/MODE", strings.NewReader(`{"value":"test"}`))
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer token")
	response, err = http.DefaultClient.Do(request)
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	require.NoError(t, response.Body.Close())

	request, err = http.NewRequest(http.MethodGet, server.URL+"/v1/env", nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer token")
	response, err = http.DefaultClient.Do(request)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.NoError(t, response.Body.Close())

	candidate := release.Candidate{Version: 1, Provider: "github-release", Release: "v1", ObservedAt: now()}
	require.NoError(t, release.SaveCandidate(setup, candidate))
	request, err = http.NewRequest(http.MethodPost, server.URL+"/v1/candidate/approve", nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer token")
	response, err = http.DefaultClient.Do(request)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.NoError(t, response.Body.Close())
}

func TestStatusReportsScheduledApproval(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n[update]\npolicy='prompt'\n[update.window]\ntimezone='UTC'\ndays=['sunday']\nstart='02:00'\nend='04:00'\n"), 0600))
	candidate := release.Candidate{Version: 1, Provider: "github-release", Release: "v1", ObservedAt: now()}
	require.NoError(t, release.SaveCandidate(setup, candidate))
	service := New(setup)
	status, err := service.statusAt(time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Equal(t, "pending", status.Decision)
	require.NoError(t, func() error { _, err := service.Authorize("approve"); return err }())
	status, err = service.statusAt(time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Equal(t, "scheduled", status.Decision)
}

func TestMutationsRecordSanitizedEvents(t *testing.T) {
	dir := t.TempDir()
	setup := filepath.Join(dir, "setup.toml")
	require.NoError(t, os.WriteFile(setup, []byte("schema-version=1\n[setup]\nname='demo'\n"), 0600))
	service := New(setup)
	require.NoError(t, service.EnvSet("MODE", "test-value"))
	require.NoError(t, service.SecretSet("API_TOKEN", "sensitive-value"))

	eventsDir := filepath.Join(dir, ".deploy-agent", "demo")
	if runtime.GOOS == "windows" {
		eventsDir = filepath.Join(dir, ".deploy-agent-demo-lifecycle")
	}
	events, err := os.ReadFile(filepath.Join(eventsDir, "events.jsonl"))
	require.NoError(t, err)
	require.Contains(t, string(events), `"type":"environment_set"`)
	require.Contains(t, string(events), `"type":"secret_set"`)
	require.Contains(t, string(events), `"revision":"API_TOKEN"`)
	require.NotContains(t, string(events), "test-value")
	require.NotContains(t, string(events), "sensitive-value")
}
