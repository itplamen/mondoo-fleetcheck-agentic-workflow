package api

import (
	"bufio"
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/mondoo-community/fleetcheck/internal/testdb"
)

const reportDownloadsMetric = "fleetcheck_report_downloads_total"

// reportDownloads reads fleetcheck_report_downloads_total{file="<file>"} from
// GET /metrics. A missing series is 0.
func reportDownloads(t *testing.T, h http.Handler, file string) float64 {
	t.Helper()
	rec := do(t, h, http.MethodGet, "/metrics", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics: status %d", rec.Code)
	}
	prefix := reportDownloadsMetric + `{file="` + file + `"} `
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

func TestGetReportFile(t *testing.T) {
	csvData := []byte("Rank,PackageName\n1,containerd\n")
	zipData := []byte("PK\x03\x04 zip data of run 1")
	oldZip := []byte("PK\x03\x04 zip data of run 2")

	type okGet struct {
		target, file, contentType string
		want                      []byte
	}
	cases := []struct {
		name       string
		ok         []okGet
		notFound   []string
		wantDeltas map[string]float64
	}{
		{
			name: "TC-8 stored files for 7 days, then 404",
			ok: []okGet{
				{target: "/v1/reports/1/patch-plan.csv", file: "patch-plan.csv", contentType: "text/csv; charset=utf-8", want: csvData},
				{target: "/v1/reports/1/findings.zip", file: "findings.zip", contentType: "application/zip", want: zipData},
			},
			notFound: []string{
				"/v1/reports/2/findings.zip",
				"/v1/reports/1/other.txt",
				"/v1/reports/99/findings.zip",
				"/v1/reports/x/findings.zip",
			},
			wantDeltas: map[string]float64{"patch-plan.csv": 1, "findings.zip": 1},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, s := newTestHandler(t)
			testdb.Exec(t, s, `INSERT INTO report_runs (id, planned_at, kind, status, started_at, finished_at, patch_plan_csv, findings_zip) VALUES
				(1, now(), 'manual', 'sent', now(), now(), $1, $2),
				(2, now() - interval '8 days', 'manual', 'sent', now() - interval '8 days', now() - interval '8 days', $3, $4)`,
				csvData, zipData, csvData, oldZip)

			before := map[string]float64{}
			for file := range tc.wantDeltas {
				before[file] = reportDownloads(t, h, file)
			}

			for _, g := range tc.ok {
				rec := doNoPanic(t, h, http.MethodGet, g.target)
				if rec.Code != http.StatusOK {
					t.Errorf("GET %s: status %d, want %d; body %q", g.target, rec.Code, http.StatusOK, rec.Body.String())
					continue
				}
				if ct := rec.Header().Get("Content-Type"); ct != g.contentType {
					t.Errorf("GET %s: Content-Type = %q, want %q", g.target, ct, g.contentType)
				}
				wantCD := `attachment; filename="` + g.file + `"`
				if cd := rec.Header().Get("Content-Disposition"); cd != wantCD {
					t.Errorf("GET %s: Content-Disposition = %q, want %q", g.target, cd, wantCD)
				}
				if !bytes.Equal(rec.Body.Bytes(), g.want) {
					t.Errorf("GET %s: body %q, want %q", g.target, rec.Body.Bytes(), g.want)
				}
			}

			for file, want := range tc.wantDeltas {
				if got := reportDownloads(t, h, file) - before[file]; got != want {
					t.Errorf("%s{file=%q} changed by %v, want %v", reportDownloadsMetric, file, got, want)
				}
			}

			for _, target := range tc.notFound {
				rec := doNoPanic(t, h, http.MethodGet, target)
				if rec.Code != http.StatusNotFound {
					t.Errorf("GET %s: status %d, want %d; body %q", target, rec.Code, http.StatusNotFound, rec.Body.String())
				}
				if got := strings.TrimSuffix(rec.Body.String(), "\n"); got != "not found" {
					t.Errorf("GET %s: body %q, want %q", target, got, "not found")
				}
			}
		})
	}
}
