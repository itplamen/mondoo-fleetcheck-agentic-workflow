package patchplan

import (
	"fmt"
	"reflect"
	"sort"
	"testing"

	"github.com/mondoo-community/fleetcheck/internal/store"
)

// finding builds one store.Finding.
func finding(assetID, spaceID, cveID, pkg, version, fixed string, cvss float64) store.Finding {
	return store.Finding{
		AssetID: assetID, SpaceID: spaceID, AssetName: "host-" + assetID, CVEID: cveID,
		PackageName: pkg, PackageVersion: version, FixedVersion: fixed, CVSS: cvss,
	}
}

// opensslFindings gives the openssl findings of TC-1 and TC-2: a-1 (spaceA)
// has openssl 1.1.1k, a-2 (spaceB) has openssl 1.1.1n. When dupArch is true,
// a-1 has CVE-2022-3602 two times (two arch rows).
func opensslFindings(spaceA, spaceB string, dupArch bool) []store.Finding {
	f := []store.Finding{
		finding("a-1", spaceA, "CVE-2022-3602", "openssl", "1.1.1k", "3.0.7", 7.5),
		finding("a-1", spaceA, "CVE-2021-3711", "openssl", "1.1.1k", "1.1.1l", 9.8),
		finding("a-1", spaceA, "CVE-2022-0778", "openssl", "1.1.1k", "1.1.1n", 7.5),
		finding("a-2", spaceB, "CVE-2022-3602", "openssl", "1.1.1n", "3.0.7", 7.5),
	}
	if dupArch {
		f = append(f, finding("a-1", spaceA, "CVE-2022-3602", "openssl", "1.1.1k", "3.0.7", 7.5))
	}
	return f
}

// actionsFor gives the findings for one action of TC-3: all assets, the first
// production assets in space-1 and the others in space-2. Each asset has one
// finding with the given CVSS.
func actionsFor(pkg string, cvss float64, production, all int) []store.Finding {
	var f []store.Finding
	for i := 0; i < all; i++ {
		space := "space-2"
		if i < production {
			space = "space-1"
		}
		f = append(f, finding(fmt.Sprintf("%s-asset-%d", pkg, i), space, "CVE-2024-0001", pkg, "1.0", "2.0", cvss))
	}
	return f
}

func TestBuild(t *testing.T) {
	cases := []struct {
		name  string
		check func(t *testing.T)
	}{
		{
			name: "TC-1 one action for each package name and target version",
			check: func(t *testing.T) {
				findings := append(opensslFindings("space-1", "space-1", false),
					finding("a-3", "space-1", "CVE-2021-23017", "nginx", "1.0.0", "1.20.1", 7.7),
					finding("a-4", "space-1", "CVE-2016-4450", "nginx", "1.0.0", "1.9.15", 7.5),
				)
				got := Build(findings, "space-1")

				type key struct{ pkg, target string }
				var keys []key
				var openssl *Action
				for i := range got {
					keys = append(keys, key{got[i].PackageName, got[i].TargetVersion})
					if got[i].PackageName == "openssl" {
						openssl = &got[i]
					}
				}
				sort.Slice(keys, func(i, j int) bool {
					if keys[i].pkg != keys[j].pkg {
						return keys[i].pkg < keys[j].pkg
					}
					return keys[i].target < keys[j].target
				})
				wantKeys := []key{{"nginx", "1.20.1"}, {"nginx", "1.9.15"}, {"openssl", "3.0.7"}}
				if !reflect.DeepEqual(keys, wantKeys) {
					t.Fatalf("actions (PackageName, TargetVersion) = %v, want %v", keys, wantKeys)
				}
				wantCVEs := []string{"CVE-2021-3711", "CVE-2022-0778", "CVE-2022-3602"}
				if !reflect.DeepEqual(openssl.CVEIDs, wantCVEs) {
					t.Errorf("openssl CVEIDs = %v, want %v", openssl.CVEIDs, wantCVEs)
				}
			},
		},
		{
			name: "TC-2 counts and distinct CVE list of the openssl action",
			check: func(t *testing.T) {
				got := Build(opensslFindings("space-1", "space-2", true), "space-1")
				if len(got) != 1 {
					t.Fatalf("Build gave %d actions, want 1: %+v", len(got), got)
				}
				a := got[0]
				if a.PackageName != "openssl" || a.TargetVersion != "3.0.7" {
					t.Errorf("action = (%q, %q), want (%q, %q)", a.PackageName, a.TargetVersion, "openssl", "3.0.7")
				}
				if a.Assets != 2 {
					t.Errorf("Assets = %d, want 2", a.Assets)
				}
				if a.ProductionAssets != 1 {
					t.Errorf("ProductionAssets = %d, want 1", a.ProductionAssets)
				}
				if a.Findings != 5 {
					t.Errorf("Findings = %d, want 5", a.Findings)
				}
				if a.MaxCVSS != 9.8 {
					t.Errorf("MaxCVSS = %v, want 9.8", a.MaxCVSS)
				}
				wantCVEs := []string{"CVE-2021-3711", "CVE-2022-0778", "CVE-2022-3602"}
				if !reflect.DeepEqual(a.CVEIDs, wantCVEs) {
					t.Errorf("CVEIDs = %v, want %v (CVE-2022-3602 one time)", a.CVEIDs, wantCVEs)
				}
			},
		},
		{
			name: "TC-3 sort by MaxCVSS, ProductionAssets, Assets, PackageName",
			check: func(t *testing.T) {
				var findings []store.Finding
				findings = append(findings, actionsFor("zlib", 5.3, 1, 1)...)
				findings = append(findings, actionsFor("pkg-d", 9.1, 2, 9)...)
				findings = append(findings, actionsFor("pkg-b", 9.1, 5, 5)...)
				findings = append(findings, actionsFor("bash", 5.3, 1, 1)...)
				findings = append(findings, actionsFor("pkg-c", 9.1, 5, 7)...)
				findings = append(findings, actionsFor("pkg-a", 9.8, 1, 1)...)

				got := Build(findings, "space-1")

				var names []string
				var ranks []int
				for _, a := range got {
					names = append(names, a.PackageName)
					ranks = append(ranks, a.Rank)
				}
				wantNames := []string{"pkg-a", "pkg-c", "pkg-b", "pkg-d", "bash", "zlib"}
				if !reflect.DeepEqual(names, wantNames) {
					t.Errorf("action order = %v, want %v", names, wantNames)
				}
				wantRanks := []int{1, 2, 3, 4, 5, 6}
				if !reflect.DeepEqual(ranks, wantRanks) {
					t.Errorf("ranks = %v, want %v", ranks, wantRanks)
				}
			},
		},
		{
			name: "TC-4 no findings gives an empty non-nil slice",
			check: func(t *testing.T) {
				got := Build(nil, "space-1")
				if got == nil {
					t.Errorf("Build(nil) = nil, want non-nil empty slice")
				}
				if len(got) != 0 {
					t.Errorf("Build(nil) has %d actions, want 0", len(got))
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, tc.check)
	}
}
