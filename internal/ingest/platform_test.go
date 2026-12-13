package ingest

import "testing"

func TestParsePlatform(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		want   Platform
		wantOK bool
	}{
		{"TC-2 windows-server-2022", "windows-server-2022", Platform{Name: "windows-server", Version: "2022"}, true},
		{"TC-2 ubuntu-24.04-arm64", "ubuntu-24.04-arm64", Platform{Name: "ubuntu", Version: "24.04-arm64"}, true},
		{"TC-2 macos-sonoma has no version", "macos-sonoma", Platform{Name: "macos-sonoma", Version: ""}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, second := parsePlatform(tc.in)
			// The contract gives the signature (Platform, bool). The second
			// value goes through `any`, so this file also compiles against
			// the old signature (Platform, error) and fails at run time.
			ok, isBool := any(second).(bool)
			if !isBool {
				t.Fatalf("parsePlatform(%q): second result is %T, want bool", tc.in, any(second))
			}
			if p != tc.want || ok != tc.wantOK {
				t.Errorf("parsePlatform(%q) = %+v, %v; want %+v, %v", tc.in, p, ok, tc.want, tc.wantOK)
			}
		})
	}
}
