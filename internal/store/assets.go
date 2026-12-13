package store

import (
	"context"
	"fmt"

	"github.com/mondoo-community/fleetcheck/internal/vuln"
)

// Asset describes a scanned host within a space.
type Asset struct {
	ID              string
	SpaceID         string
	Name            string
	Platform        string
	PlatformVersion string
}

// ListAssets returns every asset belonging to a space.
func (s *Store) ListAssets(ctx context.Context, spaceID string) ([]Asset, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, space_id, name, platform, platform_version
		FROM assets
		WHERE space_id = $1
	`, spaceID)
	if err != nil {
		return nil, fmt.Errorf("query assets: %w", err)
	}
	defer rows.Close()

	var assets []Asset
	for rows.Next() {
		var a Asset
		if err := rows.Scan(&a.ID, &a.SpaceID, &a.Name, &a.Platform, &a.PlatformVersion); err != nil {
			return nil, fmt.Errorf("scan asset: %w", err)
		}
		assets = append(assets, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate assets: %w", err)
	}

	return assets, nil
}

// PackagesForAsset returns the packages installed on a single asset.
func (s *Store) PackagesForAsset(ctx context.Context, assetID string) ([]vuln.Package, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT p.name, p.version, p.arch
		FROM asset_packages ap
		JOIN packages p ON p.id = ap.package_id
		WHERE ap.asset_id = $1
	`, assetID)
	if err != nil {
		return nil, fmt.Errorf("query packages for asset: %w", err)
	}
	defer rows.Close()

	var pkgs []vuln.Package
	for rows.Next() {
		var p vuln.Package
		if err := rows.Scan(&p.Name, &p.Version, &p.Arch); err != nil {
			return nil, fmt.Errorf("scan package: %w", err)
		}
		pkgs = append(pkgs, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate packages: %w", err)
	}

	return pkgs, nil
}
