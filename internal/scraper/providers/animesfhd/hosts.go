package animesfhd

import "strings"

// legacyBase is the origin the site used before DefaultBase. It serves the same
// pages under the same IDs, and links and watch progress saved from it remain.
const legacyBase = "https://animesfhd.net"

// AlternateURL returns the same page on the site's other origin: the legacy one
// for a current URL and the reverse. It reports false for any other URL.
func AlternateURL(raw string) (string, bool) {
	if path, ok := strings.CutPrefix(raw, DefaultBase+"/"); ok {
		return legacyBase + "/" + path, true
	}
	if path, ok := strings.CutPrefix(raw, legacyBase+"/"); ok {
		return DefaultBase + "/" + path, true
	}
	return "", false
}
