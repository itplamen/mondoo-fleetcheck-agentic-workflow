// Package vuln matches installed packages against advisory data.
package vuln

import "strings"

// IsVulnerable reports whether the installed version of a package is older
// than the version that fixes a given advisory.
func IsVulnerable(installed, fixed string) bool {
	if installed == "" || fixed == "" {
		return false
	}
	return CompareVersions(installed, fixed) < 0
}

// CompareVersions returns -1, 0 or 1 when a is lower than, equal to or higher
// than b. A version is a list of segments: runs of ASCII digits or runs of
// ASCII letters. All other characters separate segments.
func CompareVersions(a, b string) int {
	for a != "" || b != "" {
		var sa, sb string
		sa, a = nextSegment(a)
		sb, b = nextSegment(b)
		if c := compareSegments(sa, sb); c != 0 {
			return c
		}
	}
	return 0
}

// compareSegments compares two segments. An empty segment is a missing segment.
func compareSegments(a, b string) int {
	if a == "" && b == "" {
		return 0
	}
	// A missing segment is equal to the number 0.
	if a == "" && !isLetter(b[0]) {
		a = "0"
	}
	if b == "" && !isLetter(a[0]) {
		b = "0"
	}

	switch {
	case a == "":
		return -1
	case b == "":
		return 1
	case isLetter(a[0]) && isLetter(b[0]):
		return strings.Compare(a, b)
	case isLetter(a[0]):
		return -1
	case isLetter(b[0]):
		return 1
	}
	return compareNumbers(a, b)
}

// compareNumbers compares two digit runs by integer value, with no size limit.
func compareNumbers(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// nextSegment returns the first segment of s and the rest of s after it.
// It returns an empty segment when s has no segment.
func nextSegment(s string) (segment, rest string) {
	start := 0
	for start < len(s) && !isDigit(s[start]) && !isLetter(s[start]) {
		start++
	}
	if start == len(s) {
		return "", ""
	}
	end := start + 1
	digits := isDigit(s[start])
	for end < len(s) && ((digits && isDigit(s[end])) || (!digits && isLetter(s[end]))) {
		end++
	}
	return s[start:end], s[end:]
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
