package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/mondoo-community/fleetcheck/internal/ingest"
	"github.com/mondoo-community/fleetcheck/internal/patchplan"
	"github.com/mondoo-community/fleetcheck/internal/store"
	"github.com/mondoo-community/fleetcheck/internal/testdb"
)

const productionSpaceEnv = "FLEETCHECK_PRODUCTION_SPACE"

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

// getActions sends GET target to h and decodes the JSON patch plan. It stops
// the test when the status is not 200.
func getActions(t *testing.T, h http.Handler, target string) (*httptest.ResponseRecorder, []patchplan.Action) {
	t.Helper()
	rec := do(t, h, http.MethodGet, target, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d, want %d; body %q", target, rec.Code, http.StatusOK, rec.Body.String())
	}
	var actions []patchplan.Action
	if err := json.Unmarshal(rec.Body.Bytes(), &actions); err != nil {
		t.Fatalf("decode actions: %v; body %q", err, rec.Body.String())
	}
	return rec, actions
}

// doNoPanic is do, but a panic in the handler fails the test and does not
// stop the test binary.
func doNoPanic(t *testing.T, h http.Handler, method, target string) (rec *httptest.ResponseRecorder) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s %s: handler panic: %v", method, target, r)
		}
	}()
	return do(t, h, method, target, "")
}

func TestGetRemediationFormat(t *testing.T) {
	cases := []struct {
		name    string
		targets []string
	}{
		{
			name:    "TC-6 format xml and CSV give 400",
			targets: []string{"/v1/remediation?format=xml", "/v1/remediation?format=CSV"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := New(nil, nil)
			for _, target := range tc.targets {
				rec := doNoPanic(t, h, http.MethodGet, target)
				if rec.Code != http.StatusBadRequest {
					t.Errorf("GET %s: status %d, want %d; body %q", target, rec.Code, http.StatusBadRequest, rec.Body.String())
				}
			}
		})
	}
}

func TestGetRemediation(t *testing.T) {
	cases := []struct {
		name  string
		check func(t *testing.T, h http.Handler, s *store.Store)
	}{
		{
			name: "TC-7 all spaces, JSON plan, production space and SpaceID key",
			check: func(t *testing.T, h http.Handler, s *store.Store) {
				t.Run("(a) ListAllFindings gives the containerd findings of all spaces", func(t *testing.T) {
					findings, err := s.ListAllFindings(context.Background())
					if err != nil {
						t.Fatalf("ListAllFindings: %v", err)
					}
					type row struct{ assetID, spaceID, cveID string }
					var got []row
					for _, f := range findings {
						got = append(got, row{f.AssetID, f.SpaceID, f.CVEID})
					}
					sort.Slice(got, func(i, j int) bool { return got[i].assetID < got[j].assetID })
					want := []row{
						{"a-1", "space-1", "CVE-2025-4517"},
						{"a-2", "space-2", "CVE-2025-4517"},
						{"a-4", "space-2", "CVE-2025-4517"},
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("ListAllFindings (AssetID, SpaceID, CVEID) = %v, want %v", got, want)
					}
				})

				t.Run("(b) GET /v1/remediation gives one JSON action", func(t *testing.T) {
					rec, actions := getActions(t, h, "/v1/remediation")
					if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
						t.Errorf("Content-Type = %q, want %q", ct, "application/json")
					}
					if len(actions) != 1 {
						t.Fatalf("got %d actions, want 1: %+v", len(actions), actions)
					}
					a := actions[0]
					if a.PackageName != "containerd" || a.TargetVersion != "1.10.0" {
						t.Errorf("action = (%q, %q), want (%q, %q)", a.PackageName, a.TargetVersion, "containerd", "1.10.0")
					}
					if a.ProductionAssets != 1 || a.Assets != 3 {
						t.Errorf("(ProductionAssets, Assets) = (%d, %d), want (1, 3)", a.ProductionAssets, a.Assets)
					}
				})

				t.Run("(c) FLEETCHECK_PRODUCTION_SPACE=space-2 counts space-2", func(t *testing.T) {
					t.Setenv(productionSpaceEnv, "space-2")
					h2 := New(s, ingest.New(s))
					_, actions := getActions(t, h2, "/v1/remediation")
					if len(actions) != 1 {
						t.Fatalf("got %d actions, want 1: %+v", len(actions), actions)
					}
					a := actions[0]
					if a.ProductionAssets != 2 || a.Assets != 3 {
						t.Errorf("(ProductionAssets, Assets) = (%d, %d), want (2, 3)", a.ProductionAssets, a.Assets)
					}
				})

				t.Run("(d) GET /v1/findings gives the key SpaceID", func(t *testing.T) {
					rec := do(t, h, http.MethodGet, "/v1/findings?space=space-1", "")
					if rec.Code != http.StatusOK {
						t.Fatalf("GET /v1/findings: status %d, want %d; body %q", rec.Code, http.StatusOK, rec.Body.String())
					}
					var findings []map[string]any
					if err := json.Unmarshal(rec.Body.Bytes(), &findings); err != nil {
						t.Fatalf("decode findings: %v; body %q", err, rec.Body.String())
					}
					if len(findings) != 1 {
						t.Fatalf("got %d findings, want 1; body %q", len(findings), rec.Body.String())
					}
					if got, ok := findings[0]["SpaceID"]; !ok || got != "space-1" {
						t.Errorf(`finding key SpaceID = %v (present %v), want "space-1"; body %q`, got, ok, rec.Body.String())
					}
				})
			},
		},
		{
			name: "TC-8 format csv gives the CSV patch plan",
			check: func(t *testing.T, h http.Handler, s *store.Store) {
				rec := do(t, h, http.MethodGet, "/v1/remediation?format=csv", "")
				if rec.Code != http.StatusOK {
					t.Fatalf("GET /v1/remediation?format=csv: status %d, want %d; body %q", rec.Code, http.StatusOK, rec.Body.String())
				}
				if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
					t.Errorf("Content-Type = %q, want %q", ct, "text/csv; charset=utf-8")
				}
				wantCD := `attachment; filename="patch-plan.csv"`
				if cd := rec.Header().Get("Content-Disposition"); cd != wantCD {
					t.Errorf("Content-Disposition = %q, want %q", cd, wantCD)
				}
				records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
				if err != nil {
					t.Fatalf("read CSV: %v; body %q", err, rec.Body.String())
				}
				want := [][]string{
					{"Rank", "PackageName", "TargetVersion", "CVEIDs", "MaxCVSS", "ProductionAssets", "Assets", "Findings"},
					{"1", "containerd", "1.10.0", "CVE-2025-4517", "9.1", "1", "3", "3"},
				}
				if !reflect.DeepEqual(records, want) {
					t.Errorf("CSV rows = %q, want %q", records, want)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// An empty value gives the default production space, space-1.
			t.Setenv(productionSpaceEnv, "")
			h, s := newTestHandler(t)
			insertTC7Data(t, s)
			tc.check(t, h, s)
		})
	}
}
