package patchplan

import (
	"bytes"
	"encoding/csv"
	"testing"
)

func TestWriteCSV(t *testing.T) {
	cases := []struct {
		name string
		// packageNames are the PackageName values of the actions, in order.
		packageNames []string
		// wantNames are the PackageName cells, in order.
		wantNames     []string
		targetVersion string
		wantTarget    string
	}{
		{
			name:          "TC-5 formula cells get a leading quote, 1.0 has no change",
			packageNames:  []string{"=cmd", "+x", "-x", "@x"},
			wantNames:     []string{"'=cmd", "'+x", "'-x", "'@x"},
			targetVersion: "1.0",
			wantTarget:    "1.0",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var actions []Action
			for i, name := range tc.packageNames {
				actions = append(actions, Action{
					Rank: i + 1, PackageName: name, TargetVersion: tc.targetVersion,
					CVEIDs: []string{"CVE-2024-0001"}, MaxCVSS: 5.0,
					ProductionAssets: 1, Assets: 1, Findings: 1,
				})
			}

			var buf bytes.Buffer
			if err := WriteCSV(&buf, actions); err != nil {
				t.Fatalf("WriteCSV: %v", err)
			}
			records, err := csv.NewReader(&buf).ReadAll()
			if err != nil {
				t.Fatalf("read CSV: %v; body %q", err, buf.String())
			}
			if len(records) != len(actions)+1 {
				t.Fatalf("CSV has %d rows, want %d (header + actions); body %q", len(records), len(actions)+1, buf.String())
			}
			for i, want := range tc.wantNames {
				row := records[i+1]
				if len(row) < 3 {
					t.Fatalf("row %d = %q, want 8 cells", i+2, row)
				}
				if row[1] != want {
					t.Errorf("row %d PackageName cell = %q, want %q", i+2, row[1], want)
				}
				if row[2] != tc.wantTarget {
					t.Errorf("row %d TargetVersion cell = %q, want %q", i+2, row[2], tc.wantTarget)
				}
			}
		})
	}
}
