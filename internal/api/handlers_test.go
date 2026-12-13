package api

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/mondoo-community/fleetcheck/internal/ingest"
	"github.com/mondoo-community/fleetcheck/internal/store"
	"github.com/mondoo-community/fleetcheck/internal/testdb"
	"github.com/mondoo-community/fleetcheck/internal/vuln"
)

const scansReceivedMetric = "fleetcheck_scans_received_total"

// newTestHandler opens the test database, inserts space-1 and space-2, and
// returns the real API handler on this database.
func newTestHandler(t *testing.T) (http.Handler, *store.Store) {
	t.Helper()
	s := testdb.Open(t)
	testdb.InsertSpaces(t, s, "space-1", "space-2")
	return New(s, ingest.New(s)), s
}

// do sends one request to h and returns the recorded response.
func do(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// scanBody encodes reports as a POST /v1/scans body.
func scanBody(t *testing.T, reports ...ingest.Report) string {
	t.Helper()
	b, err := json.Marshal(reports)
	if err != nil {
		t.Fatalf("encode reports: %v", err)
	}
	return string(b)
}

// scansReceived reads fleetcheck_scans_received_total from GET /metrics.
func scansReceived(t *testing.T, h http.Handler) float64 {
	t.Helper()
	rec := do(t, h, http.MethodGet, "/metrics", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics: status %d", rec.Code)
	}
	sc := bufio.NewScanner(rec.Body)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, scansReceivedMetric+" ") {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, scansReceivedMetric)), 64)
		if err != nil {
			t.Fatalf("parse %q: %v", line, err)
		}
		return v
	}
	t.Fatalf("GET /metrics: %s not found", scansReceivedMetric)
	return 0
}

// assetExists reports whether the assets table has a row with id.
func assetExists(t *testing.T, s *store.Store, id string) bool {
	t.Helper()
	var n int
	if err := s.DB.QueryRowContext(context.Background(),
		`SELECT count(*) FROM assets WHERE id = $1`, id).Scan(&n); err != nil {
		t.Fatalf("count assets %s: %v", id, err)
	}
	return n > 0
}

func TestGetFindings(t *testing.T) {
	cases := []struct {
		name       string
		setup      func(t *testing.T, s *store.Store)
		space      string
		wantCVEIDs []string
	}{
		{
			name: "TC-3 containerd 1.9.0 has only CVE-2025-4517",
			setup: func(t *testing.T, s *store.Store) {
				testdb.Exec(t, s, `INSERT INTO assets (id, space_id, name, platform, platform_version)
					VALUES ('a-1', 'space-1', 'host-a-1', 'ubuntu', '22.04')`)
				testdb.Exec(t, s, `INSERT INTO packages (name, version, arch)
					VALUES ('containerd', '1.9.0', 'amd64')`)
				testdb.Exec(t, s, `INSERT INTO asset_packages (asset_id, package_id)
					SELECT 'a-1', id FROM packages WHERE name = 'containerd' AND version = '1.9.0'`)
				testdb.Exec(t, s, `INSERT INTO cves (id, summary, severity, cvss) VALUES
					('CVE-2025-4517', 'containerd critical', 'critical', 9.1),
					('CVE-2024-40635', 'containerd medium', 'medium', 5.9)`)
				testdb.Exec(t, s, `INSERT INTO cve_affects (cve_id, package_name, fixed_version) VALUES
					('CVE-2025-4517', 'containerd', '1.10.0'),
					('CVE-2024-40635', 'containerd', '1.7.19')`)
			},
			space:      "space-1",
			wantCVEIDs: []string{"CVE-2025-4517"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, s := newTestHandler(t)
			tc.setup(t, s)

			rec := do(t, h, http.MethodGet, "/v1/findings?space="+tc.space, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /v1/findings: status %d, want %d; body %q", rec.Code, http.StatusOK, rec.Body.String())
			}
			var findings []store.Finding
			if err := json.Unmarshal(rec.Body.Bytes(), &findings); err != nil {
				t.Fatalf("decode findings: %v; body %q", err, rec.Body.String())
			}
			got := []string{}
			for _, f := range findings {
				got = append(got, f.CVEID)
			}
			if !reflect.DeepEqual(got, tc.wantCVEIDs) {
				t.Errorf("finding CVEIDs = %v, want %v", got, tc.wantCVEIDs)
			}
		})
	}
}

func TestPostScans(t *testing.T) {
	report := func(assetID, spaceID, platform string, pkgs ...vuln.Package) ingest.Report {
		return ingest.Report{AssetID: assetID, AssetName: "host-" + assetID, SpaceID: spaceID, Platform: platform, Packages: pkgs}
	}
	nginx := func(version string) vuln.Package {
		return vuln.Package{Name: "nginx", Version: version, Arch: "amd64"}
	}

	cases := []struct {
		name string
		// bodies returns the POST /v1/scans bodies, in order. Each body
		// before the last must give 202.
		bodies     func(t *testing.T) []string
		wantStatus int
		// wantBody is the exact body of the last response, without the
		// final new line. Empty means no check.
		wantBody string
		// counterDelta is the change of the received counter. nil means
		// no check.
		counterDelta *float64
		check        func(t *testing.T, s *store.Store)
	}{
		{
			name: "TC-4 platform windows-server-2022 is stored and counted",
			bodies: func(t *testing.T) []string {
				return []string{scanBody(t, report("a-1", "space-1", "windows-server-2022"))}
			},
			wantStatus:   http.StatusAccepted,
			wantBody:     `{"accepted":1}`,
			counterDelta: ptr(1),
			check: func(t *testing.T, s *store.Store) {
				var name, version string
				err := s.DB.QueryRowContext(context.Background(),
					`SELECT platform, platform_version FROM assets WHERE id = 'a-1'`).Scan(&name, &version)
				if errors.Is(err, sql.ErrNoRows) {
					t.Fatalf("assets row a-1: not found")
				}
				if err != nil {
					t.Fatalf("query assets row a-1: %v", err)
				}
				if name != "windows-server" || version != "2022" {
					t.Errorf("assets row a-1 = (%q, %q), want (%q, %q)", name, version, "windows-server", "2022")
				}
			},
		},
		{
			name: "TC-5 unknown space-9 stops the full batch",
			bodies: func(t *testing.T) []string {
				return []string{scanBody(t,
					report("a-1", "space-1", "debian-12"),
					report("a-2", "space-9", "debian-12"),
				)}
			},
			wantStatus:   http.StatusInternalServerError,
			counterDelta: ptr(0),
			check: func(t *testing.T, s *store.Store) {
				for _, id := range []string{"a-1", "a-2"} {
					if assetExists(t, s, id) {
						t.Errorf("assets row %s exists, want no row", id)
					}
				}
			},
		},
		{
			name: "TC-6 second report replaces the package list of a-1",
			bodies: func(t *testing.T) []string {
				return []string{
					scanBody(t, report("a-1", "space-1", "debian-12", nginx("1.10.3"))),
					scanBody(t, report("a-1", "space-1", "debian-12", nginx("1.20.1"))),
				}
			},
			wantStatus: http.StatusAccepted,
			check: func(t *testing.T, s *store.Store) {
				got, err := s.PackagesForAsset(context.Background(), "a-1")
				if err != nil {
					t.Fatalf("PackagesForAsset(a-1): %v", err)
				}
				want := []vuln.Package{nginx("1.20.1")}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("PackagesForAsset(a-1) = %+v, want %+v", got, want)
				}
			},
		},
		{
			name: "TC-7 body that does not decode gives 400",
			bodies: func(t *testing.T) []string {
				return []string{`{`}
			},
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, s := newTestHandler(t)
			before := scansReceived(t, h)

			bodies := tc.bodies(t)
			var rec *httptest.ResponseRecorder
			for i, body := range bodies {
				rec = do(t, h, http.MethodPost, "/v1/scans", body)
				if i < len(bodies)-1 && rec.Code != http.StatusAccepted {
					t.Fatalf("POST /v1/scans #%d: status %d, want %d; body %q",
						i+1, rec.Code, http.StatusAccepted, rec.Body.String())
				}
			}

			if rec.Code != tc.wantStatus {
				t.Errorf("POST /v1/scans: status %d, want %d; body %q", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantBody != "" {
				if got := strings.TrimSuffix(rec.Body.String(), "\n"); got != tc.wantBody {
					t.Errorf("POST /v1/scans: body %q, want %q", got, tc.wantBody)
				}
			}
			if tc.counterDelta != nil {
				if got := scansReceived(t, h) - before; got != *tc.counterDelta {
					t.Errorf("%s changed by %v, want %v", scansReceivedMetric, got, *tc.counterDelta)
				}
			}
			if tc.check != nil {
				tc.check(t, s)
			}
		})
	}
}

func ptr(v float64) *float64 { return &v }
