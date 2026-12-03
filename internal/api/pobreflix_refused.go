package api

import (
	"net/url"
	"strings"
)

// pobreflixPlayerHost is the host of a listed player page, empty when the
// listing names none.
func pobreflixPlayerHost(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return u.Host
}
