package patchplan

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

var csvHeader = []string{
	"Rank", "PackageName", "TargetVersion", "CVEIDs", "MaxCVSS", "ProductionAssets", "Assets", "Findings",
}

// WriteCSV writes the actions as CSV, with a header row. A cell that a
// spreadsheet can read as a formula gets a leading quote.
func WriteCSV(w io.Writer, actions []Action) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return fmt.Errorf("write csv header: %w", err)
	}
	for _, a := range actions {
		row := []string{
			strconv.Itoa(a.Rank),
			a.PackageName,
			a.TargetVersion,
			strings.Join(a.CVEIDs, " "),
			strconv.FormatFloat(a.MaxCVSS, 'f', 1, 64),
			strconv.Itoa(a.ProductionAssets),
			strconv.Itoa(a.Assets),
			strconv.Itoa(a.Findings),
		}
		for i, cell := range row {
			row[i] = GuardCell(cell)
		}
		if err := cw.Write(row); err != nil {
			return fmt.Errorf("write csv row: %w", err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("flush csv: %w", err)
	}
	return nil
}

// GuardCell puts a quote before a cell that starts with a formula character.
func GuardCell(cell string) string {
	if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
		return "'" + cell
	}
	return cell
}
