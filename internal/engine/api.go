package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/parser"
	"github.com/AgiMaulana/discoursa/internal/session"
	"github.com/AgiMaulana/discoursa/internal/shortcode"
)

const defaultAPIBaseURL = "https://www.instagram.com/api/v1/media"

// APIEngine scrapes Instagram comments via Instagram's web JSON REST endpoints.
type APIEngine struct {
	Session session.Info
	BaseURL string
	Client  *http.Client
}

// NewAPIEngine constructs an APIEngine using the provided session.
func NewAPIEngine(sess session.Info) *APIEngine {
	return &APIEngine{
		Session: sess,
		BaseURL: defaultAPIBaseURL,
	}
}

func (e *APIEngine) httpClient(cfg models.ScrapeConfig) (*http.Client, error) {
	if e.Client != nil {
		return e.Client, nil
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.Proxy != "" {
		proxyURL, err := url.Parse(cfg.Proxy)
		if err != nil {
			return nil, &ScraperError{Msg: fmt.Sprintf("invalid proxy URL %q", cfg.Proxy), Err: err}
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

// Scrape fetches comments (and optionally nested replies) using cursor pagination.
func (e *APIEngine) Scrape(
	ctx context.Context,
	target shortcode.Target,
	cfg models.ScrapeConfig,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	startTime := time.Now()
	client, err := e.httpClient(cfg)
	if err != nil {
		return nil, err
	}

	baseURL := e.BaseURL
	if baseURL == "" {
		baseURL = defaultAPIBaseURL
	}

	dedup := parser.NewDeduplicator()
	var (
		mu             sync.Mutex
		warnings       []string
		totalReported  *int
		cursor         string
		cursorParam    = "min_id"
		stopReason     = "completed"
		postMeta       *models.PostMetadata
		fetchedParents = make(map[string]bool)
	)

	headers := e.Session.BuildAPIHeaders(target.CanonicalURL)

	// Best-effort public post/creator metadata enrichment (never fails comment collection).
	if target.MediaID != "" {
		infoEndpoint := fmt.Sprintf("%s/%s/info/", strings.TrimRight(baseURL, "/"), target.MediaID)
		infoCfg := cfg
		infoCfg.MaxRetries = 0
		if infoPayload, infoErr := e.requestJSON(ctx, client, infoEndpoint, headers, infoCfg); infoErr == nil {
			postMeta = parser.ExtractPostMetadataFromPayload(infoPayload, target.Shortcode, target.MediaID, "api")
		}
	}
	if postMeta == nil && (target.Format != "" && target.Format != "unknown" || target.OriginalURL != "") {
		postMeta = &models.PostMetadata{
			Shortcode:       target.Shortcode,
			MediaID:         target.MediaID,
			OriginalURL:     target.OriginalURL,
			Format:          target.Format,
			CollectedAt:     time.Now().UTC().Format(time.RFC3339),
			Source:          "api",
			FieldProvenance: map[string]string{},
		}
		if target.Format != "" && target.Format != "unknown" {
			postMeta.FieldProvenance["format"] = "observed"
		}
	} else if postMeta != nil {
		if postMeta.OriginalURL == "" {
			postMeta.OriginalURL = target.OriginalURL
		}
		if (postMeta.Format == "" || postMeta.Format == "unknown") && target.Format != "" && target.Format != "unknown" {
			postMeta.Format = target.Format
			if postMeta.FieldProvenance == nil {
				postMeta.FieldProvenance = map[string]string{}
			}
			postMeta.FieldProvenance["format"] = "observed"
		}
	}

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if cfg.Limit > 0 && dedup.Len() >= cfg.Limit {
			stopReason = "limit_reached"
			break
		}

		params := url.Values{}
		params.Set("can_support_threading", "true")
		params.Set("permalink_enabled", "false")
		if cursor != "" {
			paramName := cursorParam
			if paramName == "" {
				paramName = "min_id"
			}
			params.Set(paramName, cursor)
		}

		endpoint := fmt.Sprintf("%s/%s/comments/?%s", strings.TrimRight(baseURL, "/"), target.MediaID, params.Encode())
		payload, err := e.requestJSON(ctx, client, endpoint, headers, cfg)
		if err != nil {
			return nil, err
		}

		page := parser.ParseRESTv1Payload(payload, target.Shortcode, target.CanonicalURL, "", cfg.IncludeReplies)
		if page.TotalCount != nil && totalReported == nil {
			v := *page.TotalCount
			totalReported = &v
		}

		added := dedup.AddMany(page.Comments)
		if onProgress != nil {
			tr := 0
			if totalReported != nil {
				tr = *totalReported
			}
			onProgress(models.ProgressEvent{
				ScrapedCount:  dedup.Len(),
				TotalReported: tr,
				Stage:         "comments",
			})
		}

		// Interleave child reply fetching per page so cfg.Limit does not starve replies on high-comment posts.
		if cfg.IncludeReplies && (cfg.Limit <= 0 || dedup.Len() < cfg.Limit) {
			var pageParents []models.Comment
			for _, c := range page.Comments {
				if !c.IsReply && c.ReplyCount > 0 && !fetchedParents[c.ID] {
					fetchedParents[c.ID] = true
					pageParents = append(pageParents, c)
				}
			}

			if len(pageParents) > 0 {
				concurrency := cfg.Concurrency
				if concurrency < 1 {
					concurrency = 1
				}
				g, gctx := errgroup.WithContext(ctx)
				g.SetLimit(concurrency)

				for _, parent := range pageParents {
					parent := parent
					g.Go(func() error {
						replyCursor := ""
						replyCursorParam := "min_id"
						for {
							if err := gctx.Err(); err != nil {
								return err
							}
							mu.Lock()
							reached := cfg.Limit > 0 && dedup.Len() >= cfg.Limit
							mu.Unlock()
							if reached {
								return nil
							}

							rparams := url.Values{}
							if replyCursor != "" {
								pName := replyCursorParam
								if pName == "" {
									pName = "min_id"
								}
								rparams.Set(pName, replyCursor)
							}
							replyEndpoint := fmt.Sprintf("%s/%s/comments/%s/child_comments/", strings.TrimRight(baseURL, "/"), target.MediaID, parent.ID)
							if encoded := rparams.Encode(); encoded != "" {
								replyEndpoint += "?" + encoded
							}

							rPayload, rErr := e.requestJSON(gctx, client, replyEndpoint, headers, cfg)
							if rErr != nil {
								if errors.Is(rErr, context.Canceled) || errors.Is(rErr, context.DeadlineExceeded) {
									return rErr
								}
								mu.Lock()
								warnings = append(warnings, fmt.Sprintf("Skipped replies for comment %s: %v", parent.ID, rErr))
								mu.Unlock()
								return nil
							}

							rPage := parser.ParseRESTv1Payload(rPayload, target.Shortcode, target.CanonicalURL, parent.ID, false)
							mu.Lock()
							rAdded := dedup.AddMany(rPage.Comments)
							count := dedup.Len()
							mu.Unlock()

							if onProgress != nil {
								tr := 0
								if totalReported != nil {
									tr = *totalReported
								}
								onProgress(models.ProgressEvent{
									ScrapedCount:  count,
									TotalReported: tr,
									Stage:         "replies",
								})
							}

							if !rPage.HasNextPage || rPage.NextCursor == "" || rAdded == 0 {
								return nil
							}
							replyCursor = rPage.NextCursor
							if rPage.CursorParam != "" {
								replyCursorParam = rPage.CursorParam
							}
							if err := sleepJitter(gctx, cfg.DelayMin, cfg.DelayMax); err != nil {
								return err
							}
						}
					})
				}

				if err := g.Wait(); err != nil {
					return nil, err
				}
			}
		}

		if cfg.Limit > 0 && dedup.Len() >= cfg.Limit {
			stopReason = "limit_reached"
			break
		}
		if !page.HasNextPage || page.NextCursor == "" || added == 0 {
			break
		}

		cursor = page.NextCursor
		if page.CursorParam != "" {
			cursorParam = page.CursorParam
		}
		if err := sleepJitter(ctx, cfg.DelayMin, cfg.DelayMax); err != nil {
			return nil, err
		}
	}

	if len(warnings) > 0 && stopReason == "completed" {
		stopReason = "partial"
	}

	return &models.ScrapeResult{
		PostURL:            target.CanonicalURL,
		OriginalURL:        target.OriginalURL,
		Shortcode:          target.Shortcode,
		MediaID:            target.MediaID,
		EngineUsed:         "api",
		RequestLimit:       cfg.Limit,
		IncludeReplies:     cfg.IncludeReplies,
		StopReason:         stopReason,
		Comments:           dedup.ToSlice(cfg.Limit),
		TotalReportedCount: totalReported,
		ElapsedSeconds:     time.Since(startTime).Seconds(),
		Warnings:           warnings,
		PostMetadata:       postMeta,
	}, nil
}

func (e *APIEngine) requestJSON(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	headers http.Header,
	cfg models.ScrapeConfig,
) (map[string]any, error) {
	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, &ScraperError{Msg: "build request", Err: err}
		}
		req.Header = headers.Clone()

		resp, err := client.Do(req)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			lastErr = err
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &ScraperError{Msg: "network error requesting Instagram API", Err: err}
		}

		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		resp.Body.Close()

		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc := resp.Header.Get("Location")
			if loc == "" {
				loc = "login"
			}
			return nil, &AuthenticationError{
				Msg: fmt.Sprintf("Instagram redirected to %q. Run `discoursa login` or set IG_SESSION_ID.", loc),
			}
		}

		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, &AuthenticationError{
				Msg: fmt.Sprintf("Instagram API returned HTTP %d. Session may be missing or expired — run `discoursa login`.", resp.StatusCode),
			}
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			if attempt < maxRetries {
				retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
				if err := backoff(ctx, attempt, retryAfter); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &RateLimitError{
				Msg: "Instagram rate-limited requests (HTTP 429). Wait a few minutes or increase --delay-min / --delay-max.",
			}
		}

		if resp.StatusCode >= 500 {
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &ScraperError{Msg: fmt.Sprintf("Instagram server error (HTTP %d)", resp.StatusCode)}
		}

		if resp.StatusCode != http.StatusOK {
			snippet := string(bodyBytes)
			if len(snippet) > 200 {
				snippet = snippet[:200]
			}
			return nil, &ScraperError{Msg: fmt.Sprintf("unexpected HTTP %d from Instagram API: %s", resp.StatusCode, snippet)}
		}

		if readErr != nil {
			return nil, &ScraperError{Msg: "read Instagram response body", Err: readErr}
		}

		var data map[string]any
		if err := json.Unmarshal(bodyBytes, &data); err != nil {
			return nil, &ScraperError{Msg: "Instagram returned non-JSON response (possible login wall or challenge)", Err: err}
		}

		if reqLogin, _ := data["require_login"].(bool); reqLogin || data["message"] == "login_required" {
			return nil, &AuthenticationError{
				Msg: "Instagram requires login for this endpoint. Run `discoursa login`.",
			}
		}
		if data["status"] == "fail" && strings.Contains(strings.ToLower(fmt.Sprint(data["message"])), "challenge") {
			return nil, &AuthenticationError{
				Msg: "Instagram triggered a security checkpoint. Log in via `discoursa login` or use `--engine browser`.",
			}
		}

		return data, nil
	}

	return nil, &ScraperError{Msg: fmt.Sprintf("request failed after %d retries", maxRetries), Err: lastErr}
}

func parseRetryAfter(header string) time.Duration {
	if header == "" {
		return 0
	}
	secs, err := strconv.ParseFloat(strings.TrimSpace(header), 64)
	if err != nil {
		return 0
	}
	if secs < 1 {
		secs = 1
	}
	return time.Duration(secs * float64(time.Second))
}

func backoff(ctx context.Context, attempt int, override time.Duration) error {
	delay := override
	if delay <= 0 {
		secs := math.Min(30.0, math.Pow(2, float64(attempt))+0.2+rand.Float64()*0.8)
		delay = time.Duration(secs * float64(time.Second))
	}
	return sleepContext(ctx, delay)
}

func sleepJitter(ctx context.Context, minD, maxD time.Duration) error {
	if maxD <= 0 {
		return nil
	}
	if minD < 0 {
		minD = 0
	}
	if maxD < minD {
		maxD = minD
	}
	delay := minD
	if maxD > minD {
		delay += time.Duration(rand.Int64N(int64(maxD - minD)))
	}
	return sleepContext(ctx, delay)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
