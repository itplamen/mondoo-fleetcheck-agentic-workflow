// Package report makes the weekly report: the patch plan, a zip file of all
// findings, and one email with the two files.
package report

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the image has no zone files
)

// dueWindow is the time after the planned time in which a report is still due.
const dueWindow = 2 * time.Hour

// Schedule is the weekly time of the report.
type Schedule struct {
	Day          time.Weekday
	Hour, Minute int
	Location     *time.Location
}

// Due gives the latest Day at Hour:Minute in Location, at or before now. ok is
// true when now - plannedAt is less than 2 hours.
func (s Schedule) Due(now time.Time) (plannedAt time.Time, ok bool) {
	local := now.In(s.Location)
	back := (int(local.Weekday()) - int(s.Day) + 7) % 7
	plannedAt = time.Date(local.Year(), local.Month(), local.Day()-back, s.Hour, s.Minute, 0, 0, s.Location)
	if plannedAt.After(now) {
		plannedAt = time.Date(local.Year(), local.Month(), local.Day()-back-7, s.Hour, s.Minute, 0, 0, s.Location)
	}
	return plannedAt, now.Sub(plannedAt) < dueWindow
}

// Config is the configuration of the weekly report.
type Config struct {
	Enabled                                    bool
	Schedule                                   Schedule
	To                                         []string
	From, SMTPAddr, PublicURL, ProductionSpace string
}

// LoadConfig reads the report configuration from the environment.
func LoadConfig() (Config, error) {
	var cfg Config

	if v := os.Getenv("FLEETCHECK_REPORT_ENABLED"); v != "" {
		enabled, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("FLEETCHECK_REPORT_ENABLED: %w", err)
		}
		cfg.Enabled = enabled
	}

	day, err := parseDay(env("FLEETCHECK_REPORT_DAY", "Monday"))
	if err != nil {
		return Config{}, fmt.Errorf("FLEETCHECK_REPORT_DAY: %w", err)
	}
	hour, minute, err := parseClock(env("FLEETCHECK_REPORT_TIME", "07:00"))
	if err != nil {
		return Config{}, fmt.Errorf("FLEETCHECK_REPORT_TIME: %w", err)
	}
	loc, err := time.LoadLocation(env("FLEETCHECK_REPORT_TIMEZONE", "UTC"))
	if err != nil {
		return Config{}, fmt.Errorf("FLEETCHECK_REPORT_TIMEZONE: %w", err)
	}
	cfg.Schedule = Schedule{Day: day, Hour: hour, Minute: minute, Location: loc}

	for _, addr := range strings.Split(os.Getenv("FLEETCHECK_REPORT_TO"), ",") {
		if addr = strings.TrimSpace(addr); addr != "" {
			cfg.To = append(cfg.To, addr)
		}
	}
	if cfg.Enabled && len(cfg.To) == 0 {
		return Config{}, fmt.Errorf("FLEETCHECK_REPORT_TO: needed when the report is enabled")
	}

	cfg.From = env("FLEETCHECK_REPORT_FROM", "fleetcheck@localhost")
	cfg.SMTPAddr = env("FLEETCHECK_SMTP_ADDR", "localhost:1025")
	cfg.PublicURL = env("FLEETCHECK_PUBLIC_URL", "http://localhost:8080")
	cfg.ProductionSpace = env("FLEETCHECK_PRODUCTION_SPACE", "space-1")
	return cfg, nil
}

// parseDay reads an English weekday name, in any letter case.
func parseDay(v string) (time.Weekday, error) {
	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.EqualFold(v, d.String()) {
			return d, nil
		}
	}
	return 0, fmt.Errorf("%q is not an English weekday name", v)
}

// parseClock reads a 24-hour time of the form HH:MM.
func parseClock(v string) (hour, minute int, err error) {
	t, err := time.Parse("15:04", v)
	if err != nil || len(v) != len("15:04") {
		return 0, 0, fmt.Errorf("%q is not of the form HH:MM", v)
	}
	return t.Hour(), t.Minute(), nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
