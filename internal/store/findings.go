package store

import (
	"context"
	"fmt"

	"github.com/mondoo-community/fleetcheck/internal/vuln"
)

// Finding describes a vulnerable package installed on an asset.
type Finding struct {
	AssetID        string
	SpaceID        string
	AssetName      string
	CVEID          string
	PackageName    string
	PackageVersion string
	FixedVersion   string
	Severity       string
	CVSS           float64
}

// ListFindings returns every vulnerable package installed on any asset in a space.
func (s *Store) ListFindings(ctx context.Context, spaceID string) ([]Finding, error) {
	advisories, err := s.allAdvisories(ctx)
	if err != nil {
		return nil, err
	}

	assets, err := s.ListAssets(ctx, spaceID)
	if err != nil {
		return nil, err
	}

	var findings []Finding
	for _, a := range assets {
		pkgs, err := s.PackagesForAsset(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		for _, p := range pkgs {
			findings = appendFindings(findings, advisories, a, p.Name, p.Version)
		}
	}
	return findings, nil
}

// ListAllFindings returns the findings of the assets of all spaces. It reads
// the installed packages of all assets with one query.
func (s *Store) ListAllFindings(ctx context.Context) ([]Finding, error) {
	advisories, err := s.allAdvisories(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := s.DB.QueryContext(ctx, `
		SELECT a.id, a.space_id, a.name, p.name, p.version
		FROM assets a
		JOIN asset_packages ap ON ap.asset_id = a.id
		JOIN packages p ON p.id = ap.package_id
		ORDER BY a.id, p.name, p.version
	`)
	if err != nil {
		return nil, fmt.Errorf("query installed packages: %w", err)
	}
	defer rows.Close()

	var findings []Finding
	for rows.Next() {
		var a Asset
		var pkgName, pkgVersion string
		if err := rows.Scan(&a.ID, &a.SpaceID, &a.Name, &pkgName, &pkgVersion); err != nil {
			return nil, fmt.Errorf("scan installed package: %w", err)
		}
		findings = appendFindings(findings, advisories, a, pkgName, pkgVersion)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installed packages: %w", err)
	}

	return findings, nil
}

// appendFindings adds one finding for each advisory that matches a package
// installed on an asset.
func appendFindings(findings []Finding, advisories []vuln.Advisory, a Asset, pkgName, pkgVersion string) []Finding {
	for _, adv := range advisories {
		if adv.PackageName != pkgName {
			continue
		}
		if !vuln.IsVulnerable(pkgVersion, adv.FixedVersion) {
			continue
		}
		findings = append(findings, Finding{
			AssetID: a.ID, SpaceID: a.SpaceID, AssetName: a.Name, CVEID: adv.CVEID,
			PackageName: pkgName, PackageVersion: pkgVersion,
			FixedVersion: adv.FixedVersion, Severity: adv.Severity, CVSS: adv.CVSS,
		})
	}
	return findings
}

// allAdvisories returns every known advisory, joining CVE records to the
// packages they affect.
func (s *Store) allAdvisories(ctx context.Context) ([]vuln.Advisory, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT c.id, a.package_name, a.fixed_version, c.severity, c.cvss
		FROM cves c
		JOIN cve_affects a ON a.cve_id = c.id
	`)
	if err != nil {
		return nil, fmt.Errorf("query advisories: %w", err)
	}
	defer rows.Close()

	var advisories []vuln.Advisory
	for rows.Next() {
		var adv vuln.Advisory
		if err := rows.Scan(&adv.CVEID, &adv.PackageName, &adv.FixedVersion, &adv.Severity, &adv.CVSS); err != nil {
			return nil, fmt.Errorf("scan advisory: %w", err)
		}
		advisories = append(advisories, adv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate advisories: %w", err)
	}

	return advisories, nil
}
