package links

import "strings"

// Hosts are the destinations used when a service is enabled.
type Hosts struct {
	Instagram string `json:"instagram"`
	Twitter   string `json:"twitter"`
	TikTok    string `json:"tiktok"`
}

// Options is a snapshot of the preferences that affect conversion.
type Options struct {
	RemoveMetadata bool  `json:"removeMetadata"`
	Instagram      bool  `json:"instagram"`
	Twitter        bool  `json:"twitter"`
	TikTok         bool  `json:"tiktok"`
	TargetHosts    Hosts `json:"targetHosts"`
}

func Defaults() Options {
	return Options{
		Instagram: true,
		Twitter:   true,
		TikTok:    true,
		TargetHosts: Hosts{
			Instagram: "kkinstagram.com",
			Twitter:   "fixupx.com",
			TikTok:    "tnktok.com",
		},
	}
}

type service int

const (
	unknown service = iota
	instagram
	twitter
	tiktok
)

// source is the allowlist for conversion and the list of forbidden destinations.
func source(host string) service {
	switch host {
	case "instagram.com", "www.instagram.com":
		return instagram
	case "x.com", "www.x.com", "mobile.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com":
		return twitter
	case "tiktok.com", "www.tiktok.com", "m.tiktok.com":
		return tiktok
	}
	return unknown
}

// destination accepts a direct post path with an optional trailing slash.
func (o Options) destination(platform service, path string) string {
	path = strings.TrimSuffix(strings.TrimPrefix(path, "/"), "/")
	first, rest, ok := strings.Cut(path, "/")
	if !ok || first == "" || rest == "" {
		return ""
	}
	switch platform {
	case instagram:
		if o.Instagram && isInstagramPost(first, rest) {
			return o.TargetHosts.Instagram
		}
	case twitter:
		if o.Twitter && isStatus(first, rest) {
			return o.TargetHosts.Twitter
		}
	case tiktok:
		if o.TikTok && isTikTokPost(first, rest) {
			return o.TargetHosts.TikTok
		}
	}
	return ""
}

func isInstagramPost(kind, code string) bool {
	return (kind == "p" || kind == "reel" || kind == "tv") && !strings.Contains(code, "/")
}

func isStatus(handle, path string) bool {
	// X also accepts /i/status/{id} and /i/web/status/{id}.
	if handle == "i" {
		path = strings.TrimPrefix(path, "web/")
	}
	status, ok := strings.CutPrefix(path, "status/")
	id, suffix, hasMedia := strings.Cut(status, "/")
	if !ok || !digits(id) {
		return false
	}
	if !hasMedia {
		return true
	}
	kind, index, _ := strings.Cut(suffix, "/")
	return (kind == "photo" || kind == "video") && digits(index)
}

func isTikTokPost(account, path string) bool {
	if len(account) < 2 || account[0] != '@' {
		return false
	}
	kind, id, _ := strings.Cut(path, "/")
	return (kind == "video" || kind == "photo") && digits(id)
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
