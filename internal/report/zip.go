package report

import (
	"archive/zip"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"

	"github.com/mondoo-community/fleetcheck/internal/patchplan"
	"github.com/mondoo-community/fleetcheck/internal/store"
)

var findingsHeader = []string{
	"AssetID", "SpaceID", "AssetName", "CVEID", "PackageName", "PackageVersion", "FixedVersion", "Severity", "CVSS",
}

// WriteFindingsZip writes a zip file with one entry findings.csv, with all
// findings.
func WriteFindingsZip(w io.Writer, findings []store.Finding) error {
	zw := zip.NewWriter(w)
	entry, err := zw.Create("findings.csv")
	if err != nil {
		return fmt.Errorf("create zip entry: %w", err)
	}

	cw := csv.NewWriter(entry)
	if err := cw.Write(findingsHeader); err != nil {
		return fmt.Errorf("write findings header: %w", err)
	}
	for _, f := range findings {
		row := []string{
			f.AssetID, f.SpaceID, f.AssetName, f.CVEID, f.PackageName, f.PackageVersion, f.FixedVersion, f.Severity,
			strconv.FormatFloat(f.CVSS, 'f', 1, 64),
		}
		for i, cell := range row {
			row[i] = patchplan.GuardCell(cell)
		}
		if err := cw.Write(row); err != nil {
			return fmt.Errorf("write findings row: %w", err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("flush findings csv: %w", err)
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("close zip: %w", err)
	}
	return nil
}
