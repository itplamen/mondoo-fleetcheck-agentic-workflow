package report

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"reflect"
	"testing"

	"github.com/mondoo-community/fleetcheck/internal/store"
)

// readZip gives the names of the entries of a zip file and the CSV records
// of the entry findings.csv. It stops the test when the data is not a zip
// file or findings.csv is not valid CSV.
func readZip(t *testing.T, data []byte) (names []string, records [][]string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("read zip: %v (%d bytes)", err, len(data))
	}
	for _, f := range zr.File {
		names = append(names, f.Name)
		if f.Name != "findings.csv" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open findings.csv: %v", err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read findings.csv: %v", err)
		}
		records, err = csv.NewReader(bytes.NewReader(content)).ReadAll()
		if err != nil {
			t.Fatalf("parse findings.csv: %v; content %q", err, content)
		}
	}
	return names, records
}

func TestWriteFindingsZip(t *testing.T) {
	cases := []struct {
		name        string
		findings    []store.Finding
		wantRecords [][]string
	}{
		{
			name: "TC-5 2 findings give findings.csv with a header, 2 rows, '=cmd and 9.1",
			findings: []store.Finding{
				{AssetID: "a-1", SpaceID: "space-1", AssetName: "=cmd", CVEID: "CVE-2025-4517", PackageName: "containerd",
					PackageVersion: "1.9.0", FixedVersion: "1.10.0", Severity: "critical", CVSS: 9.1},
				{AssetID: "a-2", SpaceID: "space-2", AssetName: "host-a-2", CVEID: "CVE-2024-40635", PackageName: "containerd",
					PackageVersion: "1.7.0", FixedVersion: "1.7.19", Severity: "medium", CVSS: 5.9},
			},
			wantRecords: [][]string{
				{"AssetID", "SpaceID", "AssetName", "CVEID", "PackageName", "PackageVersion", "FixedVersion", "Severity", "CVSS"},
				{"a-1", "space-1", "'=cmd", "CVE-2025-4517", "containerd", "1.9.0", "1.10.0", "critical", "9.1"},
				{"a-2", "space-2", "host-a-2", "CVE-2024-40635", "containerd", "1.7.0", "1.7.19", "medium", "5.9"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WriteFindingsZip(&buf, tc.findings); err != nil {
				t.Fatalf("WriteFindingsZip: %v", err)
			}
			names, records := readZip(t, buf.Bytes())
			if !reflect.DeepEqual(names, []string{"findings.csv"}) {
				t.Errorf("zip entries = %q, want [\"findings.csv\"]", names)
			}
			if !reflect.DeepEqual(records, tc.wantRecords) {
				t.Errorf("findings.csv rows =\n%q\nwant\n%q", records, tc.wantRecords)
			}
		})
	}
}
