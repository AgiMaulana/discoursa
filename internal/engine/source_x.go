package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/AgiMaulana/discoursa/internal/engine/xsource"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
)

// XSource implements Source for X (formerly Twitter) status URLs and tweet IDs.
type XSource struct{}

// NewXSource creates an X scraper source.
func NewXSource() *XSource {
	return &XSource{}
}

// Platform returns the canonical platform identifier.
func (s *XSource) Platform() models.Platform { return models.PlatformX }

// CanHandle reports whether rawURL points to an X/Twitter host.
func (s *XSource) CanHandle(rawURL string) bool {
	return xsource.MatchURL(rawURL)
}

// ParseTarget parses an X/Twitter URL or numeric tweet ID into a platform-agnostic Target.
func (s *XSource) ParseTarget(rawURL string) (Target, error) {
	t, err := xsource.NormalizeTarget(rawURL)
	if err != nil {
		return Target{}, err
	}
	return Target{
		Platform:     models.PlatformX,
		ID:           t.TweetID,
		MediaID:      t.TweetID,
		OriginalURL:  t.OriginalURL,
		CanonicalURL: t.CanonicalURL,
		Format:       t.Format,
	}, nil
}

// Scrape orchestrates X reply scraping with auto/api/browser engine selection.
func (s *XSource) Scrape(
	ctx context.Context,
	target Target,
	cfg models.ScrapeConfig,
	sess *session.Info,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	rawTarget := target.OriginalURL
	if rawTarget == "" {
		rawTarget = target.CanonicalURL
	}
	if rawTarget == "" {
		rawTarget = cfg.PostURL
	}
	xTarget, err := xsource.NormalizeTarget(rawTarget)
	if err != nil {
		return nil, &ScraperError{Msg: err.Error()}
	}

	var activeSession session.Info
	if sess != nil {
		activeSession = *sess
	} else {
		activeSession = xsource.LoadSession(cfg.SessionPath)
	}

	engineType := cfg.Engine
	if engineType == "" {
		engineType = models.EngineAuto
	}

	browserPath := FindSystemBrowser()

	switch engineType {
	case models.EngineAPI:
		if !xsource.IsAuthenticated(activeSession) {
			return nil, &AuthenticationError{
				Msg: "The X API engine requires auth_token and ct0 cookies. Run `discoursa login --platform x` or set X_AUTH_TOKEN and X_CT0.",
			}
		}
		res, err := xsource.NewAPIEngine(activeSession).Scrape(ctx, xTarget, cfg, onProgress)
		return res, mapXError(err)

	case models.EngineBrowser:
		res, err := xsource.NewBrowserEngine(activeSession, browserPath).Scrape(ctx, xTarget, cfg, onProgress)
		return res, mapXError(err)

	case models.EngineAuto:
		var fallbackWarning string
		if xsource.IsAuthenticated(activeSession) {
			res, err := xsource.NewAPIEngine(activeSession).Scrape(ctx, xTarget, cfg, onProgress)
			if err == nil {
				return res, nil
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			fallbackWarning = fmt.Sprintf("Fast X GraphQL engine failed (%v); fell back to browser engine.", err)
		} else {
			fallbackWarning = "No saved X session found; using browser engine. Tip: run `discoursa login --platform x` to unlock the faster GraphQL API engine."
		}

		res, err := xsource.NewBrowserEngine(activeSession, browserPath).Scrape(ctx, xTarget, cfg, onProgress)
		if err != nil {
			return nil, mapXError(err)
		}
		if fallbackWarning != "" {
			res.Warnings = append([]string{fallbackWarning}, res.Warnings...)
		}
		return res, nil

	default:
		return nil, &ScraperError{Msg: fmt.Sprintf("unsupported engine %q (expected auto, api, or browser)", engineType)}
	}
}

func mapXError(err error) error {
	if err == nil {
		return nil
	}
	var authErr *xsource.AuthError
	if errors.As(err, &authErr) {
		return &AuthenticationError{Msg: authErr.Msg}
	}
	var rateErr *xsource.RateLimitError
	if errors.As(err, &rateErr) {
		return &RateLimitError{Msg: rateErr.Msg}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &ScraperError{Msg: err.Error(), Err: err}
}
