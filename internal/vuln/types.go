package vuln

// Advisory describes a known vulnerability affecting a package.
type Advisory struct {
	CVEID        string
	PackageName  string
	FixedVersion string
	Severity     string
	CVSS         float64
}

// Package describes a package installed on a host.
type Package struct {
	Name    string
	Version string
	Arch    string
}
