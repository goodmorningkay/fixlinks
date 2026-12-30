package links

import (
	"strings"
	"unicode"

	"github.com/nationallibraryofnorway/whatwg-url/url"
	"golang.org/x/net/idna"
)

// NormalizeHost accepts complete ASCII DNS names only. Check for non-ASCII
// input before case conversion or the URL parser can change its spelling.
func NormalizeHost(input string) (string, bool) {
	host := strings.TrimFunc(input, isSpace)
	if len(host) > 253 || !strings.Contains(host, ".") {
		return "", false
	}
	for i := range len(host) {
		c := host[i]
		letter := 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
		digit := '0' <= c && c <= '9'
		if !letter && !digit && c != '-' && c != '.' {
			return "", false
		}
	}

	host = strings.ToLower(host)
	if source(host) != unknown {
		return "", false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !validLabel(label) {
			return "", false
		}
	}

	// WHATWG parsing also catches compact IP addresses and numeric suffixes.
	parsed, err := url.Parse(scheme + host)
	if err != nil || parsed.Hostname() != host || parsed.IsIPv4() || parsed.IsIPv6() {
		return "", false
	}
	return host, true
}

func validLabel(label string) bool {
	if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	if !strings.HasPrefix(label, "xn--") {
		return true
	}
	decoded, err := idna.Lookup.ToUnicode(label)
	return err == nil && decoded != label && strings.IndexFunc(decoded, unicode.IsControl) < 0
}
