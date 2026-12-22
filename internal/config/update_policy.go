package config

import (
	"strings"
	"time"
)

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
