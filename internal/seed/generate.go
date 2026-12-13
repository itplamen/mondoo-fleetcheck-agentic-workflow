// Package seed populates a fresh fleetcheck database with sample spaces,
// advisories, assets, and packages, driving asset data through the same
// ingest path a real scanner would use.
package seed

import (
	"context"
	"fmt"
	"math/rand"
	"sort"

	"github.com/mondoo-community/fleetcheck/internal/ingest"
	"github.com/mondoo-community/fleetcheck/internal/store"
	"github.com/mondoo-community/fleetcheck/internal/vuln"
)

const batchSize = 500

type space struct {
	ID   string
	Name string
}

var spaces = []space{
	{ID: "space-1", Name: "Production"},
	{ID: "space-2", Name: "Staging"},
	{ID: "space-3", Name: "Development"},
}

// platforms is a weighted pool of platform identifiers handed out to
// generated assets, mixing common distributions with a couple of less
// common formats to reflect real-world fleet diversity.
var platforms = buildPlatformPool()

func buildPlatformPool() []string {
	common := []string{"ubuntu-24.04", "debian-12", "amazonlinux-2023", "rhel-9"}
	other := []string{"windows-server-2022", "ubuntu-24.04-arm64"}

	var pool []string
	for _, p := range common {
		for i := 0; i < 12; i++ {
			pool = append(pool, p)
		}
	}
	pool = append(pool, other...)
	return pool
}

// seedPackage is a fixed installed version for a package that also appears
// in the advisory data, used to give the generated fleet a predictable mix
// of common packages across assets.
type seedPackage struct {
	Name      string
	Installed string
}

var seedPackages = []seedPackage{
	{Name: "nginx", Installed: "1.10.3"},
	{Name: "curl", Installed: "8.10.1"},
	{Name: "containerd", Installed: "1.9.0"},
}

// seedPackageProbability is the odds a given seed package is added to any
// one generated asset's package list.
const seedPackageProbability = 0.35

var advisoryFixedVersionsByPackage = buildAdvisoryIndex()

func buildAdvisoryIndex() map[string][]string {
	m := map[string][]string{}
	for _, a := range Advisories {
		m[a.PackageName] = append(m[a.PackageName], a.FixedVersion)
	}
	return m
}

func isSeedPackage(name string) bool {
	for _, sp := range seedPackages {
		if sp.Name == name {
			return true
		}
	}
	return false
}

func advisoryPackageNames() []string {
	names := make([]string, 0, len(advisoryFixedVersionsByPackage))
	for name := range advisoryFixedVersionsByPackage {
		if isSeedPackage(name) {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

var fillerPackages = []string{
	"coreutils", "vim-common", "git", "jq", "tar", "gzip",
	"less", "ncurses", "readline", "htop", "tmux", "unzip",
	"ca-certificates", "tzdata",
}

var archChoices = []string{"amd64", "arm64"}

// Run seeds spaces, advisories, and n generated asset reports, submitting
// the reports to the fleetcheck server at serverURL in batches.
func Run(ctx context.Context, s *store.Store, serverURL string, n int) error {
	if err := seedSpaces(ctx, s); err != nil {
		return fmt.Errorf("seed spaces: %w", err)
	}
	if err := seedAdvisories(ctx, s); err != nil {
		return fmt.Errorf("seed advisories: %w", err)
	}

	sub := newSubmitter(serverURL)
	rng := rand.New(rand.NewSource(42))

	reports := make([]ingest.Report, 0, batchSize)
	for i := 0; i < n; i++ {
		reports = append(reports, generateReport(rng, i))
		if len(reports) == batchSize || i == n-1 {
			if err := sub.submit(ctx, reports); err != nil {
				return fmt.Errorf("submit batch: %w", err)
			}
			reports = reports[:0]
		}
	}

	return nil
}

func seedSpaces(ctx context.Context, s *store.Store) error {
	for _, sp := range spaces {
		if _, err := s.DB.ExecContext(ctx, `
			INSERT INTO spaces (id, name)
			VALUES ($1, $2)
			ON CONFLICT (id) DO NOTHING
		`, sp.ID, sp.Name); err != nil {
			return fmt.Errorf("insert space %s: %w", sp.ID, err)
		}
	}
	return nil
}

func seedAdvisories(ctx context.Context, s *store.Store) error {
	seenCVE := map[string]bool{}
	for _, a := range Advisories {
		if !seenCVE[a.CVEID] {
			seenCVE[a.CVEID] = true
			if _, err := s.DB.ExecContext(ctx, `
				INSERT INTO cves (id, summary, severity, cvss)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (id) DO NOTHING
			`, a.CVEID, fmt.Sprintf("%s affects %s", a.CVEID, a.PackageName), a.Severity, a.CVSS); err != nil {
				return fmt.Errorf("insert cve %s: %w", a.CVEID, err)
			}
		}

		if _, err := s.DB.ExecContext(ctx, `
			INSERT INTO cve_affects (cve_id, package_name, fixed_version)
			VALUES ($1, $2, $3)
			ON CONFLICT (cve_id, package_name) DO NOTHING
		`, a.CVEID, a.PackageName, a.FixedVersion); err != nil {
			return fmt.Errorf("insert cve_affects %s/%s: %w", a.CVEID, a.PackageName, err)
		}
	}
	return nil
}

func generateReport(rng *rand.Rand, idx int) ingest.Report {
	return ingest.Report{
		AssetID:   fmt.Sprintf("asset-%05d", idx),
		AssetName: fmt.Sprintf("host-%05d", idx),
		SpaceID:   spaces[idx%len(spaces)].ID,
		Platform:  platforms[rng.Intn(len(platforms))],
		Packages:  generatePackages(rng),
	}
}

// generatePackages builds an 8-14 entry package list for one asset. Each
// seed package is included independently with seedPackageProbability, then
// the list is topped up with other advisory packages and filler packages.
func generatePackages(rng *rand.Rand) []vuln.Package {
	used := map[string]bool{}
	var pkgs []vuln.Package

	for _, sp := range seedPackages {
		if rng.Float64() < seedPackageProbability {
			pkgs = append(pkgs, vuln.Package{
				Name:    sp.Name,
				Version: sp.Installed,
				Arch:    randomArch(rng),
			})
			used[sp.Name] = true
		}
	}

	target := 8 + rng.Intn(7) // 8..14

	others := advisoryPackageNames()
	rng.Shuffle(len(others), func(i, j int) { others[i], others[j] = others[j], others[i] })
	for _, name := range others {
		if len(pkgs) >= target {
			break
		}
		if used[name] {
			continue
		}
		used[name] = true
		pkgs = append(pkgs, vuln.Package{
			Name:    name,
			Version: randomAdvisoryVersion(rng, name),
			Arch:    randomArch(rng),
		})
	}

	filler := append([]string(nil), fillerPackages...)
	rng.Shuffle(len(filler), func(i, j int) { filler[i], filler[j] = filler[j], filler[i] })
	for _, name := range filler {
		if len(pkgs) >= target {
			break
		}
		if used[name] {
			continue
		}
		used[name] = true
		pkgs = append(pkgs, vuln.Package{
			Name:    name,
			Version: fmt.Sprintf("%d.%d.%d", 1+rng.Intn(9), rng.Intn(20), rng.Intn(20)),
			Arch:    randomArch(rng),
		})
	}

	return pkgs
}

// randomAdvisoryVersion picks one of name's fixed versions and returns it
// either as-is (patched) or an older version (vulnerable).
func randomAdvisoryVersion(rng *rand.Rand, name string) string {
	fixedVersions := advisoryFixedVersionsByPackage[name]
	fixed := fixedVersions[rng.Intn(len(fixedVersions))]
	if rng.Float64() < 0.5 {
		return fixed
	}
	return fmt.Sprintf("0.%d.%d", rng.Intn(9), rng.Intn(20))
}

func randomArch(rng *rand.Rand) string {
	return archChoices[rng.Intn(len(archChoices))]
}
