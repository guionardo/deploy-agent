package config

import (
	"strings"
	"time"
)

// AuthorizationDecision is the policy result for one installation request.
type AuthorizationDecision string

const (
	DecisionManual     AuthorizationDecision = "manual"
	DecisionPending    AuthorizationDecision = "pending"
	DecisionAuthorized AuthorizationDecision = "authorized"
	DecisionScheduled  AuthorizationDecision = "scheduled"
)

// InstallationDecision applies the update policy without performing an
// installation. explicit means an operator supplied the required command or
// approval for this candidate.
func (p UpdatePolicy) InstallationDecision(at time.Time, explicit bool) AuthorizationDecision {
	switch p.Mode {
	case "manual":
		if explicit {
			return DecisionAuthorized
		}
		return DecisionManual
	case "prompt":
		if !explicit {
			return DecisionPending
		}
		if p.Window == nil || p.WithinWindow(at) {
			return DecisionAuthorized
		}
		return DecisionScheduled
	case "automatic":
		if p.WithinWindow(at) {
			return DecisionAuthorized
		}
		return DecisionScheduled
	default:
		return DecisionManual
	}
}

// WithinWindow reports whether an instant falls inside the configured local
// maintenance window. For overnight windows, the configured day is the day on
// which the window starts.
func (p UpdatePolicy) WithinWindow(at time.Time) bool {
	if p.Window == nil {
		return false
	}
	location, err := time.LoadLocation(p.Window.Timezone)
	if err != nil {
		return false
	}
	start, err := time.Parse("15:04", p.Window.Start)
	if err != nil {
		return false
	}
	end, err := time.Parse("15:04", p.Window.End)
	if err != nil {
		return false
	}
	startMinutes := start.Hour()*60 + start.Minute()
	endMinutes := end.Hour()*60 + end.Minute()
	local := at.In(location)
	minutes := local.Hour()*60 + local.Minute()
	dayIsConfigured := func(day time.Weekday) bool {
		name := strings.ToLower(day.String())
		for _, configured := range p.Window.Days {
			if configured == name {
				return true
			}
		}
		return false
	}
	if startMinutes < endMinutes {
		return dayIsConfigured(local.Weekday()) && minutes >= startMinutes && minutes < endMinutes
	}
	if minutes >= startMinutes {
		return dayIsConfigured(local.Weekday())
	}
	if minutes < endMinutes {
		return dayIsConfigured((local.Weekday() + 6) % 7)
	}
	return false
}
