package seed

import "github.com/mondoo-community/fleetcheck/internal/vuln"

// Advisories is the fixed set of CVEs seeded into the database. Each entry
// affects one of the packages handed out by generatePackages.
var Advisories = []vuln.Advisory{
	{CVEID: "CVE-2024-7347", PackageName: "nginx", FixedVersion: "1.9.15", Severity: "high", CVSS: 7.5},
	{CVEID: "CVE-2021-23017", PackageName: "nginx", FixedVersion: "1.20.1", Severity: "high", CVSS: 7.7},

	{CVEID: "CVE-2025-0725", PackageName: "curl", FixedVersion: "8.9.0", Severity: "high", CVSS: 7.5},
	{CVEID: "CVE-2023-38545", PackageName: "curl", FixedVersion: "8.4.0", Severity: "high", CVSS: 7.5},

	{CVEID: "CVE-2025-4517", PackageName: "containerd", FixedVersion: "1.10.0", Severity: "critical", CVSS: 9.1},
	{CVEID: "CVE-2024-40635", PackageName: "containerd", FixedVersion: "1.7.19", Severity: "medium", CVSS: 5.9},

	{CVEID: "CVE-2022-3602", PackageName: "openssl", FixedVersion: "3.0.7", Severity: "high", CVSS: 8.1},
	{CVEID: "CVE-2021-3711", PackageName: "openssl", FixedVersion: "1.1.1l", Severity: "critical", CVSS: 9.8},
	{CVEID: "CVE-2022-0778", PackageName: "openssl", FixedVersion: "1.1.1n", Severity: "high", CVSS: 7.5},

	{CVEID: "CVE-2023-38408", PackageName: "openssh", FixedVersion: "9.3p2", Severity: "critical", CVSS: 9.8},
	{CVEID: "CVE-2016-10009", PackageName: "openssh", FixedVersion: "7.4", Severity: "medium", CVSS: 7.0},

	{CVEID: "CVE-2021-3156", PackageName: "sudo", FixedVersion: "1.9.5p2", Severity: "high", CVSS: 7.8},
	{CVEID: "CVE-2019-14287", PackageName: "sudo", FixedVersion: "1.8.28", Severity: "high", CVSS: 8.8},

	{CVEID: "CVE-2015-7547", PackageName: "glibc", FixedVersion: "2.23", Severity: "high", CVSS: 8.1},
	{CVEID: "CVE-2018-1000001", PackageName: "glibc", FixedVersion: "2.27", Severity: "medium", CVSS: 6.4},

	{CVEID: "CVE-2014-6271", PackageName: "bash", FixedVersion: "4.3", Severity: "critical", CVSS: 9.8},
	{CVEID: "CVE-2019-9924", PackageName: "bash", FixedVersion: "5.0", Severity: "medium", CVSS: 5.3},

	{CVEID: "CVE-2018-25032", PackageName: "zlib", FixedVersion: "1.2.12", Severity: "high", CVSS: 7.5},
	{CVEID: "CVE-2022-37434", PackageName: "zlib", FixedVersion: "1.2.13", Severity: "critical", CVSS: 9.8},

	{CVEID: "CVE-2021-33910", PackageName: "systemd", FixedVersion: "247.3", Severity: "high", CVSS: 7.5},
	{CVEID: "CVE-2018-15687", PackageName: "systemd", FixedVersion: "239", Severity: "medium", CVSS: 5.3},

	{CVEID: "CVE-2021-3177", PackageName: "python3", FixedVersion: "3.9.2", Severity: "high", CVSS: 8.1},
	{CVEID: "CVE-2022-45061", PackageName: "python3", FixedVersion: "3.10.8", Severity: "medium", CVSS: 6.5},

	{CVEID: "CVE-2019-5736", PackageName: "docker", FixedVersion: "18.09.2", Severity: "high", CVSS: 8.6},
	{CVEID: "CVE-2021-41091", PackageName: "docker", FixedVersion: "20.10.9", Severity: "medium", CVSS: 6.0},
}
