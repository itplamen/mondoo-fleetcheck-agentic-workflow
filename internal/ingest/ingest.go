package ingest

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/rs/zerolog/log"

	"github.com/mondoo-community/fleetcheck/internal/metrics"
	"github.com/mondoo-community/fleetcheck/internal/store"
	"github.com/mondoo-community/fleetcheck/internal/vuln"
)

// Report is a single asset's scan result, as submitted by a scanner.
type Report struct {
	AssetID   string
	AssetName string
	SpaceID   string
	Platform  string
	Packages  []vuln.Package
}

// Ingestor writes scan reports into the store.
type Ingestor struct {
	store *store.Store
}

// New returns an Ingestor backed by s.
func New(s *store.Store) *Ingestor {
	return &Ingestor{store: s}
}

// Ingest writes reports to the database inside a single transaction.
func (i *Ingestor) Ingest(ctx context.Context, reports []Report) error {
	tx, err := i.store.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	for _, r := range reports {
		platform, ok := parsePlatform(r.Platform)
		if !ok {
			log.Warn().Str("asset", r.AssetID).Str("platform", r.Platform).Msg("unrecognised platform")
		}

		if err := i.upsertAsset(ctx, tx, r, platform); err != nil {
			return err
		}
		if err := i.upsertPackages(ctx, tx, r); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	metrics.ScansReceived.Add(float64(len(reports)))
	return nil
}

// upsertAsset inserts or updates the asset row for r.
func (i *Ingestor) upsertAsset(ctx context.Context, tx *sql.Tx, r Report, platform Platform) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO assets (id, space_id, name, platform, platform_version, last_scanned_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (id) DO UPDATE SET
			name             = EXCLUDED.name,
			platform         = EXCLUDED.platform,
			platform_version = EXCLUDED.platform_version,
			last_scanned_at  = now()
	`, r.AssetID, r.SpaceID, r.AssetName, platform.Name, platform.Version)
	if err != nil {
		return fmt.Errorf("upsert asset %s: %w", r.AssetID, err)
	}
	return nil
}

// upsertPackages replaces the package list of the asset with the packages in r.
func (i *Ingestor) upsertPackages(ctx context.Context, tx *sql.Tx, r Report) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM asset_packages WHERE asset_id = $1`, r.AssetID); err != nil {
		return fmt.Errorf("clear packages of asset %s: %w", r.AssetID, err)
	}

	for _, p := range r.Packages {
		var packageID int64
		err := tx.QueryRowContext(ctx, `
			INSERT INTO packages (name, version, arch)
			VALUES ($1, $2, $3)
			ON CONFLICT (name, version, arch) DO UPDATE SET name = EXCLUDED.name
			RETURNING id
		`, p.Name, p.Version, p.Arch).Scan(&packageID)
		if err != nil {
			return fmt.Errorf("upsert package %s: %w", p.Name, err)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO asset_packages (asset_id, package_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, r.AssetID, packageID); err != nil {
			return fmt.Errorf("link package %s to asset %s: %w", p.Name, r.AssetID, err)
		}
	}
	return nil
}
