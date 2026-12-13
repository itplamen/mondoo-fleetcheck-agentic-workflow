package vuln

import "testing"

func TestIsVulnerable(t *testing.T) {
	cases := []struct {
		name      string
		installed string
		fixed     string
		want      bool
	}{
		{"older patch is vulnerable", "1.2.0", "1.3.0", true},
		{"exact fixed version is not vulnerable", "1.3.0", "1.3.0", false},
		{"newer major is not vulnerable", "2.0.0", "1.9.0", false},
		{"pre-1.0 is vulnerable", "0.9.1", "1.0.0", true},
		{"missing installed version is not vulnerable", "", "1.0.0", false},
		{"missing fixed version is not vulnerable", "1.0.0", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsVulnerable(tc.installed, tc.fixed); got != tc.want {
				t.Errorf("IsVulnerable(%q, %q) = %v, want %v", tc.installed, tc.fixed, got, tc.want)
			}
		})
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		name string
		a    string
		b    string
		want int
	}{
		{"TC-1 1.10.0 is higher than 1.9.0", "1.10.0", "1.9.0", 1},
		{"TC-1 9.3p10 is higher than 9.3p2", "9.3p10", "9.3p2", 1},
		{"TC-1 7.4 is equal to 7.4.0", "7.4", "7.4.0", 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CompareVersions(tc.a, tc.b); got != tc.want {
				t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
			}
		})
	}
}
