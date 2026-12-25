package engine

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
)

var (
	tiktokHosts = map[string]struct{}{
		"tiktok.com":     {},
		"www.tiktok.com": {},
		"m.tiktok.com":   {},
		"vm.tiktok.com":  {},
		"vt.tiktok.com":  {},
	}

	tiktokUserMediaRe = regexp.MustCompile(`^/@([^/]+)/(video|photo)/(\d{10,25})/?$`)
	tiktokMobileRe    = regexp.MustCompile(`^/v/(\d{10,25})(?:\.html)?/?$`)
	tiktokShortPathRe = regexp.MustCompile(`^/(?:t/)?([A-Za-z0-9_-]{5,})/?$`)
	tiktokBareIDRe    = regexp.MustCompile(`^\d{15,25}$`)
)

func isTikTokHost(rawURL string) bool {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	if !strings.Contains(lower, "://") {
		matchedPrefix := false
		for h := range tiktokHosts {
			if strings.HasPrefix(lower, h+"/") || lower == h {
				matchedPrefix = true
				break
			}
		}
		if !matchedPrefix {
			return false
		}
		trimmed = "https://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	_, ok := tiktokHosts[strings.ToLower(parsed.Hostname())]
	return ok
}

func normalizeTikTokURL(rawURL string) (Target, error) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return Target{}, fmt.Errorf("TikTok video URL or ID cannot be empty")
	}

	if tiktokBareIDRe.MatchString(raw) {
		return Target{
			Platform:     models.PlatformTikTok,
			OriginalURL:  raw,
			CanonicalURL: fmt.Sprintf("https://www.tiktok.com/@creator/video/%s", raw),
			ID:           raw,
			MediaID:      raw,
			Format:       "video",
		}, nil
	}

	normalized := raw
	if !strings.Contains(normalized, "://") {
		normalized = "https://" + normalized
	}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return Target{}, fmt.Errorf("invalid TikTok URL %q: %w", rawURL, err)
	}

	host := strings.ToLower(parsed.Hostname())
	if _, ok := tiktokHosts[host]; !ok {
		return Target{}, fmt.Errorf("unsupported host %q: expected a tiktok.com URL", host)
	}

	if m := tiktokUserMediaRe.FindStringSubmatch(parsed.Path); len(m) == 4 {
		handle := strings.TrimSpace(m[1])
		format := strings.ToLower(m[2])
		videoID := m[3]
		return Target{
			Platform:     models.PlatformTikTok,
			OriginalURL:  raw,
			CanonicalURL: fmt.Sprintf("https://www.tiktok.com/@%s/%s/%s", handle, format, videoID),
			ID:           videoID,
			MediaID:      videoID,
			Format:       format,
		}, nil
	}

	if m := tiktokMobileRe.FindStringSubmatch(parsed.Path); len(m) == 2 {
		videoID := m[1]
		return Target{
			Platform:     models.PlatformTikTok,
			OriginalURL:  raw,
			CanonicalURL: fmt.Sprintf("https://www.tiktok.com/@creator/video/%s", videoID),
			ID:           videoID,
			MediaID:      videoID,
			Format:       "video",
		}, nil
	}

	if host == "vm.tiktok.com" || host == "vt.tiktok.com" || strings.HasPrefix(parsed.Path, "/t/") {
		if m := tiktokShortPathRe.FindStringSubmatch(parsed.Path); len(m) == 2 {
			code := m[1]
			canon := fmt.Sprintf("https://%s%s", host, parsed.Path)
			return Target{
				Platform:     models.PlatformTikTok,
				OriginalURL:  raw,
				CanonicalURL: canon,
				ID:           code,
				Format:       "video",
			}, nil
		}
	}

	return Target{}, fmt.Errorf("could not extract TikTok video ID from path %q: expected /@user/video/<id>, /@user/photo/<id>, /v/<id>.html, or a short share link", parsed.Path)
}

// isTikTokShortURL reports whether rawURL is a short share link needing redirect resolution.
func isTikTokShortURL(rawURL string) bool {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return false
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "vm.tiktok.com" || host == "vt.tiktok.com" || strings.HasPrefix(parsed.Path, "/t/")
}

// extractTikTokAuthorHandle extracts the @handle from a canonical TikTok URL, if present.
func extractTikTokAuthorHandle(canonicalURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(canonicalURL))
	if err != nil {
		return ""
	}
	if m := tiktokUserMediaRe.FindStringSubmatch(parsed.Path); len(m) == 4 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// resolveTikTokShortURL follows HTTP redirects safely without downloading the full body
// to convert vm.tiktok.com / vt.tiktok.com / tiktok.com/t/... links into canonical Targets.
func resolveTikTokShortURL(ctx context.Context, client *http.Client, rawURL string) (Target, error) {
	if client == nil {
		client = &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	current := strings.TrimSpace(rawURL)
	if !strings.Contains(current, "://") {
		current = "https://" + current
	}

	const maxHops = 5
	for hop := 0; hop < maxHops; hop++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, current, nil)
		if err != nil {
			return Target{}, &ScraperError{Msg: "build TikTok redirect request", Err: err}
		}
		req.Header.Set("User-Agent", session.DefaultUserAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml")

		resp, err := client.Do(req)
		if err != nil {
			return Target{}, &ScraperError{Msg: "resolve TikTok short URL", Err: err}
		}
		resp.Body.Close()

		loc := strings.TrimSpace(resp.Header.Get("Location"))
		if resp.StatusCode >= 300 && resp.StatusCode < 400 && loc != "" {
			nextURL := loc
			if parsedNext, perr := url.Parse(loc); perr == nil && !parsedNext.IsAbs() {
				if base, berr := url.Parse(current); berr == nil {
					nextURL = base.ResolveReference(parsedNext).String()
				}
			}
			if resolved, nerr := normalizeTikTokURL(nextURL); nerr == nil && !isTikTokShortURL(resolved.CanonicalURL) {
				resolved.OriginalURL = rawURL
				return resolved, nil
			}
			current = nextURL
			continue
		}
		break
	}

	if resolved, nerr := normalizeTikTokURL(current); nerr == nil && !isTikTokShortURL(resolved.CanonicalURL) {
		resolved.OriginalURL = rawURL
		return resolved, nil
	}
	return Target{}, &ScraperError{Msg: fmt.Sprintf("could not resolve TikTok short link %q to a video URL", rawURL)}
}
