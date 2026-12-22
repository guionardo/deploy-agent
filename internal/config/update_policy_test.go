package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUpdatePolicyWithinWindow(t *testing.T) {
	location, err := time.LoadLocation("UTC")
	require.NoError(t, err)
	policy := UpdatePolicy{Window: &UpdateWindow{
		Timezone: "UTC",
		Days:     []string{"sunday"},
		Start:    "22:00",
		End:      "02:00",
	}}
	for _, tc := range []struct {
		name string
		date string
		want bool
	}{
		{"start of overnight window", "2026-12-20T23:00:00Z", true},
		{"continuation on next day", "2026-12-21T01:30:00Z", true},
		{"after overnight window", "2026-12-21T03:00:00Z", false},
		{"wrong start day", "2026-12-19T23:00:00Z", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instant, err := time.ParseInLocation(time.RFC3339, tc.date, location)
			require.NoError(t, err)
			require.Equal(t, tc.want, policy.WithinWindow(instant))
		})
	}
}

func TestUpdatePolicyWithinWindowUsesConfiguredTimezone(t *testing.T) {
	policy := UpdatePolicy{Window: &UpdateWindow{
		Timezone: "America/Sao_Paulo",
		Days:     []string{"sunday"},
		Start:    "02:00",
		End:      "04:00",
	}}
	instant, err := time.Parse(time.RFC3339, "2026-12-20T05:00:00Z")
	require.NoError(t, err)
	require.True(t, policy.WithinWindow(instant))
}

func TestUpdatePolicyWithoutWindowIsClosed(t *testing.T) {
	require.False(t, (UpdatePolicy{Mode: "automatic"}).WithinWindow(time.Now()))
}

func TestUpdatePolicyInstallationDecision(t *testing.T) {
	now := time.Date(2026, time.December, 20, 23, 0, 0, 0, time.UTC)
	window := &UpdateWindow{Timezone: "UTC", Days: []string{"sunday"}, Start: "22:00", End: "02:00"}
	for _, tc := range []struct {
		name     string
		policy   UpdatePolicy
		explicit bool
		want     AuthorizationDecision
	}{
		{"manual without request", UpdatePolicy{Mode: "manual"}, false, DecisionManual},
		{"manual explicit", UpdatePolicy{Mode: "manual"}, true, DecisionAuthorized},
		{"prompt awaits approval", UpdatePolicy{Mode: "prompt", Window: window}, false, DecisionPending},
		{"prompt approved in window", UpdatePolicy{Mode: "prompt", Window: window}, true, DecisionAuthorized},
		{"automatic in window", UpdatePolicy{Mode: "automatic", Window: window}, false, DecisionAuthorized},
		{"automatic outside window", UpdatePolicy{Mode: "automatic", Window: &UpdateWindow{Timezone: "UTC", Days: []string{"monday"}, Start: "02:00", End: "04:00"}}, false, DecisionScheduled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, tc.policy.InstallationDecision(now, tc.explicit))
		})
	}
}
