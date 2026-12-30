package links

// PossiblePrefix rejects large documents and unrelated URLs before Windows
// text needs a full copy. If the prefix ends early or the host needs WHATWG
// normalization, let Rewrite decide. Never limit the length of a real link.
func PossiblePrefix(prefix []uint16) bool {
	var host [32]byte
	i, n := 0, 0
	for _, c := range prefix {
		if c == 0 {
			return false
		}
		if i == 0 && (c < ' ' || isSpace(rune(c))) {
			continue
		}
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if i < len(scheme) {
			if c != uint16(scheme[i]) {
				return false
			}
			i++
			continue
		}
		switch c {
		case '/':
			return n == 0 || source(string(host[:n])) != unknown
		case ':', '@', '?', '#', '\\':
			return false
		}
		if c == '%' || c >= 128 || n == len(host) {
			return true
		}
		host[n] = byte(c)
		n++
	}
	return true
}
