package xsource

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var (
	validHosts = map[string]struct{}{
		"x.com":              {},
		"www.x.com":          {},
		"mobile.x.com":       {},
		"twitter.com":        {},
		"www.twitter.com":    {},
		"mobile.twitter.com": {},
	}
	statusPathRe = regexp.MustCompile(`^/([A-Za-z0-9_]{1,30})/status(?:es)?/(\d{5,25})(?:/.*)?$`)
	iWebPathRe   = regexp.MustCompile(`^/i/(?:web/)?status(?:es)?/(\d{5,25})(?:/.*)?$`)
	bareIDRe     = regexp.MustCompile(`^\d{10,25}$`)
)

// Target represents a normalized X (Twitter) status/post target.
type Target struct {
	OriginalURL  string
	CanonicalURL string
	TweetID      string
	AuthorHandle string
	Format       string // "tweet"
}

// MatchURL reports whether rawURL points to a supported X/Twitter host.
func MatchURL(rawURL string) bool {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return false
	}
	candidate := raw
	if !strings.Contains(candidate, "://") {
		lower := strings.ToLower(candidate)
		matchedHost := false
		for h := range validHosts {
			if strings.HasPrefix(lower, h+"/") || lower == h {
				matchedHost = true
				break
			}
		}
		if !matchedHost {
			return false
		}
		candidate = "https://" + candidate
	}
	parsed, err := url.Parse(candidate)
	if err != nil {
		return false
	}
	_, ok := validHosts[strings.ToLower(parsed.Hostname())]
	return ok
}

// NormalizeTarget parses an X/Twitter status URL or bare numeric tweet ID into a Target.
func NormalizeTarget(urlOrID string) (Target, error) {
	raw := strings.TrimSpace(urlOrID)
	if raw == "" {
		return Target{}, fmt.Errorf("X post URL or tweet ID cannot be empty")
	}

	if bareIDRe.MatchString(raw) {
		return Target{
			OriginalURL:  raw,
			CanonicalURL: fmt.Sprintf("https://x.com/i/status/%s", raw),
			TweetID:      raw,
			Format:       "tweet",
		}, nil
	}

	candidate := raw
	if !strings.Contains(candidate, "://") {
		lower := strings.ToLower(candidate)
		matchedHost := false
		for h := range validHosts {
			if strings.HasPrefix(lower, h+"/") || lower == h {
				matchedHost = true
				break
			}
		}
		if matchedHost {
			candidate = "https://" + candidate
		} else {
			return Target{}, fmt.Errorf("invalid X post URL or tweet ID: %q", urlOrID)
		}
	}

	parsed, err := url.Parse(candidate)
	if err != nil {
		return Target{}, fmt.Errorf("invalid X URL %q: %w", urlOrID, err)
	}
	host := strings.ToLower(parsed.Hostname())
	if _, ok := validHosts[host]; !ok {
		return Target{}, fmt.Errorf("unsupported host %q: expected an x.com or twitter.com URL", host)
	}

	path := parsed.Path
	if m := iWebPathRe.FindStringSubmatch(path); len(m) == 2 {
		return Target{
			OriginalURL:  raw,
			CanonicalURL: fmt.Sprintf("https://x.com/i/status/%s", m[1]),
			TweetID:      m[1],
			Format:       "tweet",
		}, nil
	}
	if m := statusPathRe.FindStringSubmatch(path); len(m) == 3 {
		handle := m[1]
		tweetID := m[2]
		return Target{
			OriginalURL:  raw,
			CanonicalURL: fmt.Sprintf("https://x.com/%s/status/%s", handle, tweetID),
			TweetID:      tweetID,
			AuthorHandle: handle,
			Format:       "tweet",
		}, nil
	}

	return Target{}, fmt.Errorf("could not extract tweet ID from URL path %q: expected /<user>/status/<id>", path)
}
