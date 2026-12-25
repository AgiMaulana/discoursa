package engine

import (
	"context"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
)

// Scrape orchestrates comment scraping across supported platforms (Instagram, YouTube, X, TikTok).
// Platform is auto-detected from cfg.PostURL unless cfg.Platform is explicitly set.
func Scrape(
	ctx context.Context,
	cfg models.ScrapeConfig,
	sess *session.Info,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	src, err := ResolveSource(cfg.PostURL, cfg.Platform)
	if err != nil {
		return nil, err
	}
	target, err := src.ParseTarget(cfg.PostURL)
	if err != nil {
		return nil, &ScraperError{Msg: err.Error(), Err: err}
	}
	return src.Scrape(ctx, target, cfg, sess, onProgress)
}
