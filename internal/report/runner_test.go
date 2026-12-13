package report

import (
	"bufio"
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/mondoo-community/fleetcheck/internal/store"
	"github.com/mondoo-community/fleetcheck/internal/testdb"
)

const runsTotalMetric = "fleetcheck_report_runs_total"

// fakeSender records the messages. Send returns err.
type fakeSender struct {
	msgs []Message
	err  error
}

func (f *fakeSender) Send(ctx context.Context, m Message) error {
	f.msgs = append(f.msgs, m)
	return f.err
}

// insertTC7Data inserts the "TC-7 data" of the slice 2 spec. The spaces
// space-1 and space-2 must exist.
func insertTC7Data(t *testing.T, s *store.Store) {
	t.Helper()
	testdb.Exec(t, s, `INSERT INTO cves (id, summary, severity, cvss) VALUES
		('CVE-2025-4517', 'containerd critical', 'critical', 9.1),
		('CVE-2024-40635', 'containerd medium', 'medium', 5.9)`)
	testdb.Exec(t, s, `INSERT INTO cve_affects (cve_id, package_name, fixed_version) VALUES
		('CVE-2025-4517', 'containerd', '1.10.0'),
		('CVE-2024-40635', 'containerd', '1.7.19')`)
	testdb.Exec(t, s, `INSERT INTO assets (id, space_id, name, platform, platform_version) VALUES
		('a-1', 'space-1', 'host-a-1', 'ubuntu', '22.04'),
		('a-2', 'space-2', 'host-a-2', 'ubuntu', '22.04'),
		('a-3', 'space-1', 'host-a-3', 'ubuntu', '22.04'),
		('a-4', 'space-2', 'host-a-4', 'ubuntu', '22.04')`)
	testdb.Exec(t, s, `INSERT INTO packages (name, version, arch) VALUES
		('containerd', '1.9.0', 'amd64'),
		('curl', '8.10.1', 'amd64')`)
	testdb.Exec(t, s, `INSERT INTO asset_packages (asset_id, package_id)
		SELECT a.id, p.id FROM (VALUES ('a-1'), ('a-2'), ('a-4')) AS a(id)
		CROSS JOIN packages p WHERE p.name = 'containerd' AND p.version = '1.9.0'`)
	testdb.Exec(t, s, `INSERT INTO asset_packages (asset_id, package_id)
		SELECT 'a-3', id FROM packages WHERE name = 'curl' AND version = '8.10.1'`)
}

// runsTotal reads fleetcheck_report_runs_total{result="<result>"} from the
// default Prometheus registry. A missing series is 0.
func runsTotal(t *testing.T, result string) float64 {
	t.Helper()
	rec := httptest.NewRecorder()
	promhttp.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics: status %d", rec.Code)
	}
	prefix := runsTotalMetric + `{result="` + result + `"} `
	sc := bufio.NewScanner(rec.Body)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, prefix)), 64)
		if err != nil {
			t.Fatalf("parse %q: %v", line, err)
		}
		return v
	}
	return 0
}

// runRow is one report_runs row.
type runRow struct {
	id             int64
	kind, status   string
	errText        string
	finished       bool
	patchPlanCSV   []byte
	findingsZip    []byte
	hasPatchPlan   bool
	hasFindingsZip bool
}

// reportRuns gives the report_runs rows that match where, ordered by id.
func reportRuns(t *testing.T, s *store.Store, where string, args ...any) []runRow {
	t.Helper()
	rows, err := s.DB.QueryContext(context.Background(), `
		SELECT id, kind, status, error, finished_at IS NOT NULL, patch_plan_csv, findings_zip
		FROM report_runs WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		t.Fatalf("query report_runs: %v", err)
	}
	defer rows.Close()
	var out []runRow
	for rows.Next() {
		var r runRow
		if err := rows.Scan(&r.id, &r.kind, &r.status, &r.errText, &r.finished, &r.patchPlanCSV, &r.findingsZip); err != nil {
			t.Fatalf("scan report_runs: %v", err)
		}
		r.hasPatchPlan = r.patchPlanCSV != nil
		r.hasFindingsZip = r.findingsZip != nil
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate report_runs: %v", err)
	}
	return out
}

// attachment gives the attachment of m with the name, or stops the test.
func attachment(t *testing.T, m Message, name string) Attachment {
	t.Helper()
	for _, a := range m.Attachments {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("message has no attachment %q", name)
	return Attachment{}
}

// hasLine reports whether body has a line that is exactly line.
func hasLine(body, line string) bool {
	for _, l := range strings.Split(body, "\n") {
		if strings.TrimSuffix(l, "\r") == line {
			return true
		}
	}
	return false
}

func TestRunnerRun(t *testing.T) {
	// P is the planned time of the runs.
	p := time.Date(2026, 12, 7, 7, 0, 0, 0, time.UTC)
	cfg := Config{
		Enabled:         true,
		Schedule:        Schedule{Day: time.Monday, Hour: 7, Minute: 0, Location: time.UTC},
		To:              []string{"lead@northwind.example"},
		From:            "fleetcheck@localhost",
		SMTPAddr:        "localhost:1025",
		PublicURL:       "http://localhost:8080",
		ProductionSpace: "space-1",
	}
	// wantPatchPlan is the CSV of TC-8 of the slice 2 spec.
	wantPatchPlan := [][]string{
		{"Rank", "PackageName", "TargetVersion", "CVEIDs", "MaxCVSS", "ProductionAssets", "Assets", "Findings"},
		{"1", "containerd", "1.10.0", "CVE-2025-4517", "9.1", "1", "3", "3"},
	}

	cases := []struct {
		name    string
		sendErr error
		check   func(t *testing.T, r *Runner, sender *fakeSender, s *store.Store)
	}{
		{
			name: "TC-6 schedule run sends once, stores the files and clears expired files; manual runs always start",
			check: func(t *testing.T, r *Runner, sender *fakeSender, s *store.Store) {
				ctx := context.Background()
				var oldID int64
				if err := s.DB.QueryRowContext(ctx, `
					INSERT INTO report_runs (planned_at, kind, status, started_at, finished_at, patch_plan_csv, findings_zip)
					VALUES (now() - interval '8 days', 'manual', 'sent', now() - interval '8 days', now() - interval '8 days', 'old csv', 'old zip')
					RETURNING id`).Scan(&oldID); err != nil {
					t.Fatalf("insert old report run: %v", err)
				}

				t.Run("(a) Run at P with KindSchedule", func(t *testing.T) {
					sentBefore := runsTotal(t, "sent")
					ran, err := r.Run(ctx, p, KindSchedule)
					if err != nil || !ran {
						t.Fatalf("Run(P, schedule) = (%v, %v), want (true, nil)", ran, err)
					}
					if len(sender.msgs) != 1 {
						t.Fatalf("sent %d messages, want 1", len(sender.msgs))
					}
					m := sender.msgs[0]
					if !reflect.DeepEqual(m.To, cfg.To) {
						t.Errorf("message To = %q, want %q", m.To, cfg.To)
					}
					if m.From != cfg.From {
						t.Errorf("message From = %q, want %q", m.From, cfg.From)
					}
					// Date is P in the schedule Location (UTC), format 2006-01-02.
					if want := "Fleetcheck weekly report 2026-12-07"; m.Subject != want {
						t.Errorf("message Subject = %q, want %q", m.Subject, want)
					}

					plan := attachment(t, m, "patch-plan.csv")
					records, err := csv.NewReader(strings.NewReader(string(plan.Data))).ReadAll()
					if err != nil {
						t.Fatalf("read patch-plan.csv: %v; data %q", err, plan.Data)
					}
					if !reflect.DeepEqual(records, wantPatchPlan) {
						t.Errorf("patch-plan.csv rows = %q, want %q", records, wantPatchPlan)
					}
					zipFile := attachment(t, m, "findings.zip")
					_, zipRecords := readZip(t, zipFile.Data)
					if len(zipRecords) != 4 {
						t.Errorf("findings.csv has %d records, want 4 (header + 3 rows): %q", len(zipRecords), zipRecords)
					}

					runs := reportRuns(t, s, `kind = 'schedule'`)
					if len(runs) != 1 {
						t.Fatalf("got %d schedule report runs, want 1", len(runs))
					}
					run := runs[0]
					if run.status != "sent" {
						t.Errorf("status = %q, want %q", run.status, "sent")
					}
					if !run.finished {
						t.Errorf("finished_at is NULL, want a time")
					}
					// Links: <PublicURL>/v1/reports/<id>/<file>, with the id of the claimed run.
					base := cfg.PublicURL + "/v1/reports/" + strconv.FormatInt(run.id, 10) + "/"
					for _, line := range []string{
						"Patch plan: " + base + "patch-plan.csv",
						"All findings: " + base + "findings.zip",
					} {
						if !hasLine(m.Body, line) {
							t.Errorf("message Body has no line %q; body:\n%s", line, m.Body)
						}
					}
					if !run.hasPatchPlan || !run.hasFindingsZip {
						t.Errorf("stored files (patch_plan_csv, findings_zip) present = (%v, %v), want (true, true)", run.hasPatchPlan, run.hasFindingsZip)
					}
					if !reflect.DeepEqual(run.patchPlanCSV, plan.Data) {
						t.Errorf("stored patch_plan_csv = %q, want the attached patch-plan.csv %q", run.patchPlanCSV, plan.Data)
					}
					if !reflect.DeepEqual(run.findingsZip, zipFile.Data) {
						t.Errorf("stored findings_zip (%d bytes) is not the attached findings.zip (%d bytes)", len(run.findingsZip), len(zipFile.Data))
					}

					old := reportRuns(t, s, `id = $1`, oldID)
					if len(old) != 1 {
						t.Fatalf("got %d rows for the old report run, want 1", len(old))
					}
					if old[0].hasPatchPlan || old[0].hasFindingsZip {
						t.Errorf("old run files (patch_plan_csv, findings_zip) present = (%v, %v), want (false, false)", old[0].hasPatchPlan, old[0].hasFindingsZip)
					}

					if got := runsTotal(t, "sent") - sentBefore; got != 1 {
						t.Errorf("%s{result=\"sent\"} changed by %v, want 1", runsTotalMetric, got)
					}
				})

				t.Run("(b) Run at P with KindSchedule again does not run", func(t *testing.T) {
					before := len(sender.msgs)
					ran, err := r.Run(ctx, p, KindSchedule)
					if err != nil || ran {
						t.Errorf("Run(P, schedule) again = (%v, %v), want (false, nil)", ran, err)
					}
					if got := len(sender.msgs) - before; got != 0 {
						t.Errorf("sent %d messages, want 0", got)
					}
					if runs := reportRuns(t, s, `kind = 'schedule'`); len(runs) != 1 {
						t.Errorf("got %d schedule report runs, want 1", len(runs))
					}
				})

				t.Run("(c) Run 2 times at P with KindManual sends 2 messages", func(t *testing.T) {
					before := len(sender.msgs)
					for i := 1; i <= 2; i++ {
						ran, err := r.Run(ctx, p, KindManual)
						if err != nil || !ran {
							t.Errorf("Run(P, manual) #%d = (%v, %v), want (true, nil)", i, ran, err)
						}
					}
					if got := len(sender.msgs) - before; got != 2 {
						t.Errorf("sent %d messages, want 2", got)
					}
				})
			},
		},
		{
			name:    "TC-7 send error boom sets the status failed and keeps the files",
			sendErr: errors.New("boom"),
			check: func(t *testing.T, r *Runner, sender *fakeSender, s *store.Store) {
				failedBefore := runsTotal(t, "failed")
				_, err := r.Run(context.Background(), p, KindManual)
				if err == nil {
					t.Errorf("Run(P, manual) error = nil, want an error")
				}

				runs := reportRuns(t, s, `kind = 'manual'`)
				if len(runs) != 1 {
					t.Fatalf("got %d manual report runs, want 1", len(runs))
				}
				run := runs[0]
				if run.status != "failed" {
					t.Errorf("status = %q, want %q", run.status, "failed")
				}
				if !run.finished {
					t.Errorf("finished_at is NULL, want a time")
				}
				if !strings.Contains(run.errText, "boom") {
					t.Errorf("error = %q, want a text that contains %q", run.errText, "boom")
				}
				if !run.hasPatchPlan || !run.hasFindingsZip {
					t.Errorf("stored files (patch_plan_csv, findings_zip) present = (%v, %v), want (true, true)", run.hasPatchPlan, run.hasFindingsZip)
				}
				if got := runsTotal(t, "failed") - failedBefore; got != 1 {
					t.Errorf("%s{result=\"failed\"} changed by %v, want 1", runsTotalMetric, got)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testdb.Open(t)
			testdb.InsertSpaces(t, s, "space-1", "space-2")
			insertTC7Data(t, s)
			sender := &fakeSender{err: tc.sendErr}
			r := &Runner{Store: s, Sender: sender, Config: cfg}
			tc.check(t, r, sender, s)
		})
	}
}
