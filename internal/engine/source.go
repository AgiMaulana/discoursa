package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
)

// Target represents a normalized scrape target across supported platforms.
type Target struct {
	Platform     models.Platform
	ID           string // Instagram shortcode, YouTube video ID, X tweet ID, or TikTok aweme_id
	MediaID      string // Instagram numeric media ID or TikTok aweme_id (empty/same for YouTube/X)
	OriginalURL  string
	CanonicalURL string
	Format       string // e.g. "post", "reel", "tv", "video", "shorts", "photo", "tweet", "unknown"
}

// Source implements URL matching, normalization, and comment scraping for a single platform.
type Source interface {
	Platform() models.Platform
	CanHandle(rawURL string) bool
	ParseTarget(rawURL string) (Target, error)
	Scrape(
		ctx context.Context,
		target Target,
		cfg models.ScrapeConfig,
		sess *session.Info,
		onProgress models.ProgressFunc,
	) (*models.ScrapeResult, error)
}

// NormalizePlatform maps common aliases to canonical models.Platform values.
func NormalizePlatform(name string) models.Platform {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "auto":
		return models.PlatformAuto
	case "ig", "instagram", "insta":
		return models.PlatformInstagram
	case "yt", "youtube", "youtu.be":
		return models.PlatformYouTube
	case "x", "twitter", "x.com", "twitter.com":
		return models.PlatformX
	case "tt", "tiktok", "tiktok.com":
		return models.PlatformTikTok
	case "threads", "threads.net", "threads.com":
		return models.PlatformThreads
	default:
		return models.Platform(strings.ToLower(strings.TrimSpace(name)))
	}
}

// DefaultSources returns the built-in scraper sources in detection order.
// Explicit host-based sources (YouTube, X, TikTok, Threads) are checked before Instagram's bare-shortcode fallback.
func DefaultSources() []Source {
	return []Source{
		NewYouTubeSource(),
		NewXSource(),
		NewTikTokSource(),
		NewThreadsSource(),
		NewInstagramSource(),
	}
}

// ResolveSource selects a Source matching rawURL, or honoring an explicit platform override.
func ResolveSource(rawURL string, platform models.Platform) (Source, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, &ScraperError{Msg: "post or video URL cannot be empty"}
	}

	sources := DefaultSources()
	p := NormalizePlatform(string(platform))
	if p != models.PlatformAuto {
		for _, s := range sources {
			if s.Platform() == p {
				return s, nil
			}
		}
		return nil, &ScraperError{Msg: fmt.Sprintf("unsupported platform %q (supported: auto, instagram, youtube, x, tiktok, threads)", p)}
	}

	for _, s := range sources {
		if s.CanHandle(trimmed) {
			return s, nil
		}
	}

	return nil, &ScraperError{Msg: fmt.Sprintf("unsupported URL %q: expected an Instagram, YouTube, X, TikTok, or Threads URL (or Instagram shortcode)", rawURL)}
}

// ParseTarget resolves the appropriate Source and normalizes rawURL into a Target.
func ParseTarget(rawURL string, platform models.Platform) (Target, error) {
	src, err := ResolveSource(rawURL, platform)
	if err != nil {
		return Target{}, err
	}
	target, err := src.ParseTarget(rawURL)
	if err != nil {
		return Target{}, &ScraperError{Msg: err.Error(), Err: err}
	}
	return target, nil
}
