package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
	"github.com/AgiMaulana/discoursa/internal/shortcode"
)

// InstagramSource adapts Instagram's API and browser engines to the Source interface.
type InstagramSource struct{}

// NewInstagramSource returns a new InstagramSource.
func NewInstagramSource() *InstagramSource {
	return &InstagramSource{}
}

func (s *InstagramSource) Platform() models.Platform {
	return models.PlatformInstagram
}

func (s *InstagramSource) CanHandle(rawURL string) bool {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return false
	}
	_, err := shortcode.Normalize(trimmed)
	return err == nil
}

func (s *InstagramSource) ParseTarget(rawURL string) (Target, error) {
	t, err := shortcode.Normalize(rawURL)
	if err != nil {
		return Target{}, err
	}
	return Target{
		Platform:     models.PlatformInstagram,
		ID:           t.Shortcode,
		MediaID:      t.MediaID,
		OriginalURL:  t.OriginalURL,
		CanonicalURL: t.CanonicalURL,
		Format:       t.Format,
	}, nil
}

func (s *InstagramSource) Scrape(
	ctx context.Context,
	target Target,
	cfg models.ScrapeConfig,
	sess *session.Info,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	igTarget := shortcode.Target{
		OriginalURL:  target.OriginalURL,
		CanonicalURL: target.CanonicalURL,
		Shortcode:    target.ID,
		MediaID:      target.MediaID,
		Format:       target.Format,
	}

	var activeSession session.Info
	if sess != nil {
		activeSession = *sess
	} else {
		activeSession = session.Load(cfg.SessionPath)
	}

	engineType := cfg.Engine
	if engineType == "" {
		engineType = models.EngineAuto
	}

	var (
		res *models.ScrapeResult
		err error
	)

	switch engineType {
	case models.EngineAPI:
		if !activeSession.IsAuthenticated() {
			return nil, &AuthenticationError{
				Msg: "The fast API engine requires an authenticated session. Run `discoursa login` or set IG_SESSION_ID.",
			}
		}
		res, err = NewAPIEngine(activeSession).Scrape(ctx, igTarget, cfg, onProgress)

	case models.EngineBrowser:
		res, err = NewBrowserEngine(activeSession).Scrape(ctx, igTarget, cfg, onProgress)

	case models.EngineAuto:
		var fallbackWarning string
		if activeSession.IsAuthenticated() {
			res, err = NewAPIEngine(activeSession).Scrape(ctx, igTarget, cfg, onProgress)
			if err == nil {
				res.Platform = string(models.PlatformInstagram)
				return res, nil
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			fallbackWarning = fmt.Sprintf("Fast API engine failed (%v); fell back to browser engine.", err)
		} else {
			fallbackWarning = "No saved Instagram session found; using browser engine. Tip: run `discoursa login` to unlock the 10x faster API engine."
		}

		res, err = NewBrowserEngine(activeSession).Scrape(ctx, igTarget, cfg, onProgress)
		if err != nil {
			return nil, err
		}
		if fallbackWarning != "" {
			res.Warnings = append([]string{fallbackWarning}, res.Warnings...)
		}

	default:
		return nil, &ScraperError{Msg: fmt.Sprintf("unsupported engine %q (expected auto, api, or browser)", engineType)}
	}

	if err != nil {
		return nil, err
	}
	res.Platform = string(models.PlatformInstagram)
	return res, nil
}
