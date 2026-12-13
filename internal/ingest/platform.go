package ingest

type Platform struct {
	Name    string
	Version string
}

// parsePlatform splits a platform identifier of the form "name-version". The
// name is the text before the first "-" that has an ASCII digit after it. If
// there is no such "-", or the name is empty, ok is false and p is the full
// string as name with no version.
func parsePlatform(s string) (p Platform, ok bool) {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '-' && s[i+1] >= '0' && s[i+1] <= '9' {
			if i == 0 {
				break
			}
			return Platform{Name: s[:i], Version: s[i+1:]}, true
		}
	}
	return Platform{Name: s, Version: ""}, false
}
