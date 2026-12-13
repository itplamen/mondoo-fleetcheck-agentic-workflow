// Package patchplan groups findings into patch actions and sorts them in
// priority order.
package patchplan

import (
	"sort"

	"github.com/mondoo-community/fleetcheck/internal/store"
	"github.com/mondoo-community/fleetcheck/internal/vuln"
)

// Action is one patch action: update one package to one target version.
type Action struct {
	Rank             int // 1 is the most important action
	PackageName      string
	TargetVersion    string
	CVEIDs           []string // distinct, sorted ascending
	MaxCVSS          float64
	ProductionAssets int
	Assets           int
	Findings         int
}

// installKey identifies one package version installed on one asset.
type installKey struct {
	assetID, packageName, packageVersion string
}

// actionKey identifies one action.
type actionKey struct {
	packageName, targetVersion string
}

// accumulator collects the findings of one action.
type accumulator struct {
	cveIDs           map[string]struct{}
	assets           map[string]struct{}
	productionAssets map[string]struct{}
	maxCVSS          float64
	findings         int
}

// Build groups findings into actions and sorts them. The target version of a
// package installed on an asset is the highest fixed version of its findings.
func Build(findings []store.Finding, productionSpaceID string) []Action {
	targets := make(map[installKey]string)
	for _, f := range findings {
		k := installKey{f.AssetID, f.PackageName, f.PackageVersion}
		if t, ok := targets[k]; !ok || vuln.CompareVersions(f.FixedVersion, t) > 0 {
			targets[k] = f.FixedVersion
		}
	}

	groups := make(map[actionKey]*accumulator)
	for _, f := range findings {
		k := actionKey{f.PackageName, targets[installKey{f.AssetID, f.PackageName, f.PackageVersion}]}
		acc := groups[k]
		if acc == nil {
			acc = &accumulator{
				cveIDs:           make(map[string]struct{}),
				assets:           make(map[string]struct{}),
				productionAssets: make(map[string]struct{}),
			}
			groups[k] = acc
		}
		acc.cveIDs[f.CVEID] = struct{}{}
		acc.assets[f.AssetID] = struct{}{}
		if f.SpaceID == productionSpaceID {
			acc.productionAssets[f.AssetID] = struct{}{}
		}
		if f.CVSS > acc.maxCVSS {
			acc.maxCVSS = f.CVSS
		}
		acc.findings++
	}

	actions := make([]Action, 0, len(groups))
	for k, acc := range groups {
		cveIDs := make([]string, 0, len(acc.cveIDs))
		for id := range acc.cveIDs {
			cveIDs = append(cveIDs, id)
		}
		sort.Strings(cveIDs)
		actions = append(actions, Action{
			PackageName:      k.packageName,
			TargetVersion:    k.targetVersion,
			CVEIDs:           cveIDs,
			MaxCVSS:          acc.maxCVSS,
			ProductionAssets: len(acc.productionAssets),
			Assets:           len(acc.assets),
			Findings:         acc.findings,
		})
	}

	sort.Slice(actions, func(i, j int) bool { return before(actions[i], actions[j]) })
	for i := range actions {
		actions[i].Rank = i + 1
	}
	return actions
}

// before reports whether action a has a higher priority than action b.
func before(a, b Action) bool {
	if a.MaxCVSS != b.MaxCVSS {
		return a.MaxCVSS > b.MaxCVSS
	}
	if a.ProductionAssets != b.ProductionAssets {
		return a.ProductionAssets > b.ProductionAssets
	}
	if a.Assets != b.Assets {
		return a.Assets > b.Assets
	}
	if a.PackageName != b.PackageName {
		return a.PackageName < b.PackageName
	}
	if c := vuln.CompareVersions(a.TargetVersion, b.TargetVersion); c != 0 {
		return c < 0
	}
	return a.TargetVersion < b.TargetVersion
}
