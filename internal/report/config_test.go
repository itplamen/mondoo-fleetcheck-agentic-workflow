package report

import (
	"os"
	"reflect"
	"testing"
	"time"
)

func TestScheduleDue(t *testing.T) {
	sofia, err := time.LoadLocation("Europe/Sofia")
	if err != nil {
		t.Fatalf("load location Europe/Sofia: %v", err)
	}
	mondayUTC := Schedule{Day: time.Monday, Hour: 7, Minute: 0, Location: time.UTC}
	mondaySofia := Schedule{Day: time.Monday, Hour: 7, Minute: 0, Location: sofia}
	// at gives 2026-12-07 (a Monday) at h:m UTC.
	at := func(h, m int) time.Time { return time.Date(2026, 12, 7, h, m, 0, 0, time.UTC) }

	// The contract defines plannedAt also when ok is false: the latest
	// Monday 07:00 at or before now.
	lastWeek := time.Date(2026, 11, 30, 7, 0, 0, 0, time.UTC)

	cases := []struct {
		name        string
		schedule    Schedule
		now         time.Time
		wantOK      bool
		wantPlanned time.Time
	}{
		{name: "TC-1 Monday 07:00 UTC, now 07:00 UTC is ok with 07:00 UTC", schedule: mondayUTC, now: at(7, 0), wantOK: true, wantPlanned: at(7, 0)},
		{name: "TC-1 Monday 07:00 UTC, now 06:59 UTC is not ok", schedule: mondayUTC, now: at(6, 59), wantOK: false, wantPlanned: lastWeek},
		{name: "TC-1 Monday 07:00 UTC, now 08:59 UTC is ok with 07:00 UTC", schedule: mondayUTC, now: at(8, 59), wantOK: true, wantPlanned: at(7, 0)},
		{name: "TC-1 Monday 07:00 UTC, now 09:00 UTC is not ok", schedule: mondayUTC, now: at(9, 0), wantOK: false, wantPlanned: at(7, 0)},
		{name: "TC-1 Monday 07:00 Europe/Sofia, now 05:30 UTC is ok with 05:00 UTC", schedule: mondaySofia, now: at(5, 30), wantOK: true, wantPlanned: at(5, 0)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			planned, ok := tc.schedule.Due(tc.now)
			if ok != tc.wantOK {
				t.Errorf("Due(%s) ok = %v, want %v (plannedAt %s)", tc.now, ok, tc.wantOK, planned)
			}
			if !planned.Equal(tc.wantPlanned) {
				t.Errorf("Due(%s) plannedAt = %s, want %s", tc.now, planned.UTC(), tc.wantPlanned)
			}
		})
	}
}

// configVars are the environment variables that LoadConfig reads.
var configVars = []string{
	"FLEETCHECK_REPORT_ENABLED",
	"FLEETCHECK_REPORT_DAY",
	"FLEETCHECK_REPORT_TIME",
	"FLEETCHECK_REPORT_TIMEZONE",
	"FLEETCHECK_REPORT_TO",
	"FLEETCHECK_REPORT_FROM",
	"FLEETCHECK_SMTP_ADDR",
	"FLEETCHECK_PUBLIC_URL",
	"FLEETCHECK_PRODUCTION_SPACE",
}

// unsetConfigVars removes all configVars from the environment. The old
// values come back when the test ends.
func unsetConfigVars(t *testing.T) {
	t.Helper()
	for _, k := range configVars {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatalf("unset %s: %v", k, err)
		}
	}
}

func TestLoadConfig(t *testing.T) {
	defaults := Config{
		Enabled:         false,
		Schedule:        Schedule{Day: time.Monday, Hour: 7, Minute: 0, Location: time.UTC},
		To:              nil,
		From:            "fleetcheck@localhost",
		SMTPAddr:        "localhost:1025",
		PublicURL:       "http://localhost:8080",
		ProductionSpace: "space-1",
	}
	withTo := defaults
	withTo.To = []string{"a@x.example", "b@x.example"}

	cases := []struct {
		name string
		env  map[string]string
		// want is checked only when wantErr is false.
		want    Config
		wantErr bool
	}{
		{name: "TC-2 no variables give the defaults", env: nil, want: defaults},
		{name: "TC-2 TO with spaces and an empty item gives 2 addresses", env: map[string]string{"FLEETCHECK_REPORT_TO": " a@x.example, ,b@x.example"}, want: withTo},
		{name: "TC-2 DAY=Funday gives an error", env: map[string]string{"FLEETCHECK_REPORT_DAY": "Funday"}, wantErr: true},
		{name: "TC-2 TIME=7am gives an error", env: map[string]string{"FLEETCHECK_REPORT_TIME": "7am"}, wantErr: true},
		{name: "TC-2 TIMEZONE=Mars/Base gives an error", env: map[string]string{"FLEETCHECK_REPORT_TIMEZONE": "Mars/Base"}, wantErr: true},
		{name: "TC-2 ENABLED=yes gives an error", env: map[string]string{"FLEETCHECK_REPORT_ENABLED": "yes"}, wantErr: true},
		{name: "TC-2 ENABLED=true with no TO gives an error", env: map[string]string{"FLEETCHECK_REPORT_ENABLED": "true"}, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			unsetConfigVars(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			got, err := LoadConfig()
			if tc.wantErr {
				if err == nil {
					t.Errorf("LoadConfig() error = nil, want an error; config %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadConfig() error = %v, want nil", err)
			}
			checkConfig(t, got, tc.want)
		})
	}
}

// checkConfig compares each field of got with want. An empty To and a nil To
// are equal. Locations are equal when they have the same name.
func checkConfig(t *testing.T, got, want Config) {
	t.Helper()
	if got.Enabled != want.Enabled {
		t.Errorf("Enabled = %v, want %v", got.Enabled, want.Enabled)
	}
	gs, ws := got.Schedule, want.Schedule
	if gs.Day != ws.Day || gs.Hour != ws.Hour || gs.Minute != ws.Minute {
		t.Errorf("Schedule = %s %02d:%02d, want %s %02d:%02d", gs.Day, gs.Hour, gs.Minute, ws.Day, ws.Hour, ws.Minute)
	}
	if gs.Location == nil {
		t.Errorf("Schedule.Location = nil, want %s", ws.Location)
	} else if gs.Location.String() != ws.Location.String() {
		t.Errorf("Schedule.Location = %s, want %s", gs.Location, ws.Location)
	}
	if len(got.To) != 0 || len(want.To) != 0 {
		if !reflect.DeepEqual(got.To, want.To) {
			t.Errorf("To = %q, want %q", got.To, want.To)
		}
	}
	if got.From != want.From {
		t.Errorf("From = %q, want %q", got.From, want.From)
	}
	if got.SMTPAddr != want.SMTPAddr {
		t.Errorf("SMTPAddr = %q, want %q", got.SMTPAddr, want.SMTPAddr)
	}
	if got.PublicURL != want.PublicURL {
		t.Errorf("PublicURL = %q, want %q", got.PublicURL, want.PublicURL)
	}
	if got.ProductionSpace != want.ProductionSpace {
		t.Errorf("ProductionSpace = %q, want %q", got.ProductionSpace, want.ProductionSpace)
	}
}
