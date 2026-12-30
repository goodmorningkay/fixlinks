// Package links converts one direct social post URL without network access.
package links

import (
	"strings"
	"unicode"

	"github.com/nationallibraryofnorway/whatwg-url/url"
)

const scheme = "https://"

// Rewrite preserves outer whitespace and returns an empty string when the
// clipboard must stay unchanged. Both paths use the same service rules.
func Rewrite(input string, options Options) string {
	left := strings.TrimLeftFunc(input, isSpace)
	before := input[:len(input)-len(left)]
	// The original URL parser also skipped leading C0 controls after trim.
	for len(left) > 0 && left[0] < ' ' && !isSpace(rune(left[0])) {
		left = left[1:]
	}
	if len(left) <= len(scheme) || !strings.EqualFold(left[:len(scheme)], scheme) {
		return ""
	}
	raw := strings.TrimRightFunc(left, isSpace)
	after := left[len(raw):]
	rest := raw[len(scheme):]
	end := strings.IndexAny(rest, "/?#")
	if end < 0 || rest[end] != '/' {
		return ""
	}
	authority, tail := rest[:end], rest[end:]
	if strings.ContainsAny(authority, ":@") { // explicit port or credentials
		return ""
	}

	// Reject an unrelated site before scanning a potentially large document.
	platform := unknown
	if authority != "" && literal(authority) && !strings.Contains(authority, "%") {
		platform = source(strings.ToLower(authority))
		if platform == unknown {
			return ""
		}
	}
	if !validURLText(rest) {
		return ""
	}

	path := tail
	if i := strings.IndexAny(tail, "?#"); i >= 0 {
		path = tail[:i]
	}
	if platform == unknown || !literal(tail) || strings.Contains(path, "/.") || strings.Contains(path, "%") {
		return rewriteNormalized(raw, before, after, options)
	}

	// Common ASCII posts need only a host substitution and one allocation.
	host := options.destination(platform, path)
	if host == "" {
		return ""
	}
	if options.RemoveMetadata {
		tail = path
	}
	return before + scheme + strings.ToLower(host) + tail + after
}

// Use the original app's WHATWG URL semantics when parsing can change the
// hostname, escape a character or resolve a dot segment.
func rewriteNormalized(raw, before, after string, options Options) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme() != "https" || u.Username() != "" || u.Password() != "" || u.Port() != "" {
		return ""
	}
	host := options.destination(source(u.Hostname()), u.Pathname())
	if host == "" {
		return ""
	}
	u.SetHostname(host)
	if options.RemoveMetadata {
		u.SetSearch("")
		u.SetHash("")
	}
	return before + u.String() + after
}

// isSpace matches JavaScript trim and \s, including U+FEFF but excluding U+0085.
func isSpace(r rune) bool {
	return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r)
}

// validURLText checks the text after the initial HTTPS scheme. A second URL
// anywhere in the path, query or fragment disqualifies the whole input.
func validURLText(s string) bool {
	for i, r := range s {
		switch r {
		case '\\':
			return false
		case '%':
			if i+2 >= len(s) || !hex(s[i+1]) || !hex(s[i+2]) {
				return false
			}
		case 'h', 'H':
			if startsURL(s[i:]) {
				return false
			}
		default:
			if isSpace(r) {
				return false
			}
		}
	}
	return true
}

func startsURL(s string) bool {
	if len(s) < len("http://") || !strings.EqualFold(s[:4], "http") {
		return false
	}
	// The original case-insensitive Unicode match also accepts the long s.
	suffix := s[4:]
	return strings.HasPrefix(suffix, "://") || strings.HasPrefix(suffix, "s://") ||
		strings.HasPrefix(suffix, "S://") || strings.HasPrefix(suffix, "ſ://")
}

func hex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'F' || c >= 'a' && c <= 'f'
}

// literal reports whether these characters can pass through without escaping.
func literal(s string) bool {
	for i := range len(s) {
		c := s[i]
		if c < '!' || c > '~' {
			return false
		}
		switch c {
		case '"', '\'', '<', '>', '^', '`', '{', '}':
			return false
		}
	}
	return true
}
