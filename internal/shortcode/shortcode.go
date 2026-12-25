package shortcode

import (
	"fmt"
	"math/big"
	"net/url"
	"regexp"
	"strings"
)

const instagramAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

var (
	charToVal       = buildCharMap()
	postPathRe      = regexp.MustCompile(`^/(?:[^/]+/)?(p|reel|reels|tv)/([A-Za-z0-9_-]{5,})/?$`)
	bareShortcodeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{5,45}$`)
	validHosts      = map[string]struct{}{
		"instagram.com":     {},
		"www.instagram.com": {},
		"m.instagram.com":   {},
		"instagr.am":        {},
	}
)

func buildCharMap() map[byte]int64 {
	m := make(map[byte]int64, len(instagramAlphabet))
	for i := 0; i < len(instagramAlphabet); i++ {
		m[instagramAlphabet[i]] = int64(i)
	}
	return m
}

// Target represents a normalized Instagram post/reel target.
type Target struct {
	OriginalURL  string
	CanonicalURL string
	Shortcode    string
	MediaID      string
	Format       string // "post", "reel", "tv", "unknown"
}

// Extract extracts the Instagram shortcode from a post/reel/tv URL or bare shortcode.
func Extract(urlOrCode string) (string, error) {
	raw := strings.TrimSpace(urlOrCode)
	if raw == "" {
		return "", fmt.Errorf("Instagram post URL or shortcode cannot be empty")
	}

	if strings.Contains(raw, "://") ||
		strings.HasPrefix(raw, "instagram.com") ||
		strings.HasPrefix(raw, "www.instagram.com") ||
		strings.HasPrefix(raw, "m.instagram.com") ||
		strings.HasPrefix(raw, "instagr.am") {
		normalized := raw
		if !strings.Contains(normalized, "://") {
			normalized = "https://" + normalized
		}
		parsed, err := url.Parse(normalized)
		if err != nil {
			return "", fmt.Errorf("invalid Instagram URL %q: %w", urlOrCode, err)
		}
		host := strings.ToLower(parsed.Hostname())
		if _, ok := validHosts[host]; !ok {
			return "", fmt.Errorf("unsupported host %q: expected an instagram.com URL", host)
		}
		match := postPathRe.FindStringSubmatch(parsed.Path)
		if len(match) < 3 {
			return "", fmt.Errorf("could not extract shortcode from URL path %q: expected /p/<code>/, /reel/<code>/, or /tv/<code>/", parsed.Path)
		}
		return match[2], nil
	}

	if bareShortcodeRe.MatchString(raw) {
		return raw, nil
	}

	return "", fmt.Errorf("invalid Instagram post URL or shortcode: %q", urlOrCode)
}

// ToMediaID converts an Instagram shortcode to its numeric media ID offline.
// For private-account shortcodes (>28 chars), only the first 11 characters encode the ID.
func ToMediaID(code string) (string, error) {
	if code == "" {
		return "", fmt.Errorf("shortcode cannot be empty")
	}
	if len(code) > 28 {
		code = code[:11]
	}

	base := big.NewInt(64)
	mediaID := big.NewInt(0)
	for i := 0; i < len(code); i++ {
		val, ok := charToVal[code[i]]
		if !ok {
			return "", fmt.Errorf("invalid character %q in Instagram shortcode %q", code[i], code)
		}
		mediaID.Mul(mediaID, base)
		mediaID.Add(mediaID, big.NewInt(val))
	}
	return mediaID.String(), nil
}

// FromMediaID converts a numeric Instagram media ID back into its base64 shortcode.
func FromMediaID(mediaID string) (string, error) {
	part := strings.SplitN(strings.TrimSpace(mediaID), "_", 2)[0]
	num, ok := new(big.Int).SetString(part, 10)
	if !ok {
		return "", fmt.Errorf("invalid numeric media ID %q", mediaID)
	}
	if num.Sign() < 0 {
		return "", fmt.Errorf("media_id must be non-negative")
	}
	if num.Sign() == 0 {
		return string(instagramAlphabet[0]), nil
	}

	base := big.NewInt(64)
	rem := new(big.Int)
	var chars []byte
	for num.Sign() > 0 {
		num.QuoRem(num, base, rem)
		chars = append(chars, instagramAlphabet[rem.Int64()])
	}
	for i, j := 0, len(chars)-1; i < j; i, j = i+1, j-1 {
		chars[i], chars[j] = chars[j], chars[i]
	}
	return string(chars), nil
}

// ExtractFormat infers the public post subtype ("post", "reel", "tv", "unknown") from a URL path.
func ExtractFormat(urlOrCode string) string {
	raw := strings.TrimSpace(urlOrCode)
	if raw == "" {
		return "unknown"
	}
	if strings.Contains(raw, "://") ||
		strings.HasPrefix(raw, "instagram.com") ||
		strings.HasPrefix(raw, "www.instagram.com") ||
		strings.HasPrefix(raw, "m.instagram.com") ||
		strings.HasPrefix(raw, "instagr.am") {
		normalized := raw
		if !strings.Contains(normalized, "://") {
			normalized = "https://" + normalized
		}
		if parsed, err := url.Parse(normalized); err == nil {
			match := postPathRe.FindStringSubmatch(parsed.Path)
			if len(match) >= 3 {
				switch strings.ToLower(match[1]) {
				case "reel", "reels":
					return "reel"
				case "tv":
					return "tv"
				case "p":
					return "post"
				}
			}
		}
	}
	return "unknown"
}

// Normalize parses any Instagram post/reel URL or bare shortcode into a Target.
func Normalize(urlOrCode string) (Target, error) {
	code, err := Extract(urlOrCode)
	if err != nil {
		return Target{}, err
	}
	mediaID, err := ToMediaID(code)
	if err != nil {
		return Target{}, err
	}
	format := ExtractFormat(urlOrCode)
	orig := strings.TrimSpace(urlOrCode)
	return Target{
		OriginalURL:  orig,
		CanonicalURL: fmt.Sprintf("https://www.instagram.com/p/%s/", code),
		Shortcode:    code,
		MediaID:      mediaID,
		Format:       format,
	}, nil
}
