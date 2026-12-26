package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/parser"
	"github.com/AgiMaulana/discoursa/internal/session"
)

const (
	defaultYouTubeWatchBaseURL = "https://www.youtube.com"
	defaultYouTubeAPIBaseURL   = "https://www.youtube.com/youtubei/v1"
)

// YouTubeSource adapts YouTubeEngine to the Source interface.
type YouTubeSource struct {
	Engine *YouTubeEngine
}

// NewYouTubeSource returns a YouTubeSource backed by the default InnerTube engine.
func NewYouTubeSource() *YouTubeSource {
	return &YouTubeSource{
		Engine: NewYouTubeEngine(),
	}
}

func (s *YouTubeSource) Platform() models.Platform {
	return models.PlatformYouTube
}

func (s *YouTubeSource) CanHandle(rawURL string) bool {
	return parser.IsYouTubeURL(rawURL)
}

func (s *YouTubeSource) ParseTarget(rawURL string) (Target, error) {
	id, format, err := parser.ExtractYouTubeID(rawURL, true)
	if err != nil {
		return Target{}, err
	}
	return Target{
		Platform:     models.PlatformYouTube,
		ID:           id,
		MediaID:      id,
		OriginalURL:  strings.TrimSpace(rawURL),
		CanonicalURL: fmt.Sprintf("https://www.youtube.com/watch?v=%s", id),
		Format:       format,
	}, nil
}

func (s *YouTubeSource) Scrape(
	ctx context.Context,
	target Target,
	cfg models.ScrapeConfig,
	_ *session.Info,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	eng := s.Engine
	if eng == nil {
		eng = NewYouTubeEngine()
	}
	return eng.Scrape(ctx, target, cfg, onProgress)
}

// YouTubeEngine scrapes public YouTube comments via the InnerTube web API (youtubei/v1/next).
// No API key, login, or browser cookies are required for public videos and Shorts.
type YouTubeEngine struct {
	WatchBaseURL string
	APIBaseURL   string
	Client       *http.Client
	NowFunc      func() time.Time
}

// NewYouTubeEngine constructs a YouTubeEngine with default YouTube endpoints.
func NewYouTubeEngine() *YouTubeEngine {
	return &YouTubeEngine{
		WatchBaseURL: defaultYouTubeWatchBaseURL,
		APIBaseURL:   defaultYouTubeAPIBaseURL,
	}
}

func (e *YouTubeEngine) now() time.Time {
	if e.NowFunc != nil {
		return e.NowFunc().UTC()
	}
	return time.Now().UTC()
}

func (e *YouTubeEngine) httpClient(cfg models.ScrapeConfig) (*http.Client, error) {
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
	}, nil
}

// Scrape fetches top-level YouTube comments (and optionally threaded replies) using InnerTube continuations.
func (e *YouTubeEngine) Scrape(
	ctx context.Context,
	target Target,
	cfg models.ScrapeConfig,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	startTime := time.Now()
	client, err := e.httpClient(cfg)
	if err != nil {
		return nil, err
	}

	watchBase := strings.TrimRight(e.WatchBaseURL, "/")
	if watchBase == "" {
		watchBase = defaultYouTubeWatchBaseURL
	}
	apiBase := strings.TrimRight(e.APIBaseURL, "/")
	if apiBase == "" {
		apiBase = defaultYouTubeAPIBaseURL
	}

	watchURL := fmt.Sprintf("%s/watch?v=%s", watchBase, url.QueryEscape(target.ID))
	html, err := e.fetchWatchPage(ctx, client, watchURL, cfg)
	if err != nil {
		return nil, err
	}

	boot, err := parser.ExtractYouTubePageBootstrap(html)
	if err != nil {
		return nil, &ScraperError{Msg: err.Error(), Err: err}
	}

	postMeta := parser.ExtractYouTubeVideoMetadata(boot.InitialData, target.ID, target.OriginalURL, target.Format)
	cursor := parser.ExtractYouTubeCommentsContinuation(boot.InitialData)
	if cursor == "" {
		return &models.ScrapeResult{
			Platform:       string(models.PlatformYouTube),
			PostURL:        target.CanonicalURL,
			OriginalURL:    target.OriginalURL,
			Shortcode:      target.ID,
			MediaID:        target.ID,
			EngineUsed:     "youtube_innertube",
			RequestLimit:   cfg.Limit,
			IncludeReplies: cfg.IncludeReplies,
			StopReason:     "comments_unavailable",
			Comments:       []models.Comment{},
			ElapsedSeconds: time.Since(startTime).Seconds(),
			Warnings:       []string{"No comments continuation token found (comments may be disabled on this video)."},
			PostMetadata:   postMeta,
		}, nil
	}

	dedup := parser.NewDeduplicator()
	seenReplyTokens := make(map[string]bool)
	var (
		mu            sync.Mutex
		warnings      []string
		totalReported *int
		stopReason    = "completed"
	)

	nextEndpoint := fmt.Sprintf("%s/next?key=%s", apiBase, url.QueryEscape(boot.APIKey))
	now := e.now()

	type replyJob struct {
		parentID string
		token    string
	}

	fetchRepliesBatch := func(jobs []replyJob) error {
		if len(jobs) == 0 {
			return nil
		}
		concurrency := cfg.Concurrency
		if concurrency < 1 {
			concurrency = 1
		}
		const maxDepth = 3
		frontier := jobs
		for depth := 0; depth < maxDepth && len(frontier) > 0; depth++ {
			mu.Lock()
			reached := cfg.Limit > 0 && dedup.Len() >= cfg.Limit
			mu.Unlock()
			if reached {
				return nil
			}

			var nextFrontier []replyJob
			g, gctx := errgroup.WithContext(ctx)
			g.SetLimit(concurrency)

			for _, job := range frontier {
				job := job
				g.Go(func() error {
					replyCursor := job.token
					for replyCursor != "" {
						if err := gctx.Err(); err != nil {
							return err
						}
						mu.Lock()
						reached := cfg.Limit > 0 && dedup.Len() >= cfg.Limit
						mu.Unlock()
						if reached {
							return nil
						}

						rPayload, rErr := e.postContinuation(gctx, client, nextEndpoint, boot.ClientVersion, replyCursor, target.CanonicalURL, cfg)
						if rErr != nil {
							if errors.Is(rErr, context.Canceled) || errors.Is(rErr, context.DeadlineExceeded) {
								return rErr
							}
							mu.Lock()
							warnings = append(warnings, fmt.Sprintf("Skipped replies for comment %s: %v", job.parentID, rErr))
							mu.Unlock()
							return nil
						}

						rPage := parser.ParseYouTubeCommentsPage(rPayload, target.ID, target.CanonicalURL, job.parentID, now)
						mu.Lock()
						rAdded := dedup.AddMany(rPage.Comments)
						count := dedup.Len()
						for cid, tok := range rPage.ReplyTokens {
							if tok != "" && !seenReplyTokens[tok] {
								seenReplyTokens[tok] = true
								nextFrontier = append(nextFrontier, replyJob{parentID: cid, token: tok})
							}
						}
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

						if rPage.NextCursor == "" || rAdded == 0 || seenReplyTokens[rPage.NextCursor] {
							return nil
						}
						mu.Lock()
						seenReplyTokens[rPage.NextCursor] = true
						mu.Unlock()
						replyCursor = rPage.NextCursor
						if err := sleepJitter(gctx, cfg.DelayMin, cfg.DelayMax); err != nil {
							return err
						}
					}
					return nil
				})
			}

			if err := g.Wait(); err != nil {
				return err
			}
			frontier = nextFrontier
		}
		return nil
	}

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if cfg.Limit > 0 && dedup.Len() >= cfg.Limit {
			stopReason = "limit_reached"
			break
		}

		payload, err := e.postContinuation(ctx, client, nextEndpoint, boot.ClientVersion, cursor, target.CanonicalURL, cfg)
		if err != nil {
			return nil, err
		}

		page := parser.ParseYouTubeCommentsPage(payload, target.ID, target.CanonicalURL, "", now)
		if page.CommentsDisabled {
			stopReason = "comments_disabled"
			warnings = append(warnings, "Comments are turned off for this YouTube video.")
			break
		}
		if page.TotalCount != nil && totalReported == nil {
			v := *page.TotalCount
			totalReported = &v
			if postMeta != nil && postMeta.CommentCount == nil {
				postMeta.CommentCount = &v
				postMeta.FieldProvenance["comment_count"] = "observed"
			}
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

		// Interleave reply fetching per page so cfg.Limit does not starve replies on high-comment videos.
		if cfg.IncludeReplies && len(page.ReplyTokens) > 0 && (cfg.Limit <= 0 || dedup.Len() < cfg.Limit) {
			var pageJobs []replyJob
			for _, c := range page.Comments {
				if tok := page.ReplyTokens[c.ID]; tok != "" && !seenReplyTokens[tok] {
					seenReplyTokens[tok] = true
					pageJobs = append(pageJobs, replyJob{parentID: c.ID, token: tok})
				}
			}
			if err := fetchRepliesBatch(pageJobs); err != nil {
				return nil, err
			}
		}

		if cfg.Limit > 0 && dedup.Len() >= cfg.Limit {
			stopReason = "limit_reached"
			break
		}
		if page.NextCursor == "" || added == 0 {
			break
		}

		cursor = page.NextCursor
		if err := sleepJitter(ctx, cfg.DelayMin, cfg.DelayMax); err != nil {
			return nil, err
		}
	}

	if len(warnings) > 0 && stopReason == "completed" {
		stopReason = "partial"
	}

	return &models.ScrapeResult{
		Platform:           string(models.PlatformYouTube),
		PostURL:            target.CanonicalURL,
		OriginalURL:        target.OriginalURL,
		Shortcode:          target.ID,
		MediaID:            target.ID,
		EngineUsed:         "youtube_innertube",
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

func (e *YouTubeEngine) fetchWatchPage(
	ctx context.Context,
	client *http.Client,
	watchURL string,
	cfg models.ScrapeConfig,
) (string, error) {
	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, watchURL, nil)
		if err != nil {
			return "", &ScraperError{Msg: "build YouTube watch request", Err: err}
		}
		req.Header.Set("User-Agent", session.DefaultUserAgent)
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		req.Header.Set("Cookie", "CONSENT=YES+cb")

		resp, err := client.Do(req)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return "", err
			}
			lastErr = err
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return "", err
				}
				continue
			}
			return "", &ScraperError{Msg: "network error fetching YouTube watch page", Err: err}
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 15<<20))
		resp.Body.Close()

		if resp.StatusCode == http.StatusTooManyRequests {
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, parseRetryAfter(resp.Header.Get("Retry-After"))); err != nil {
					return "", err
				}
				continue
			}
			return "", &RateLimitError{Msg: "YouTube rate-limited requests (HTTP 429). Wait a few minutes or increase --delay-min / --delay-max."}
		}
		if resp.StatusCode >= 500 {
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return "", err
				}
				continue
			}
			return "", &ScraperError{Msg: fmt.Sprintf("YouTube server error (HTTP %d)", resp.StatusCode)}
		}
		if resp.StatusCode != http.StatusOK {
			return "", &ScraperError{Msg: fmt.Sprintf("unexpected HTTP %d fetching YouTube watch page", resp.StatusCode)}
		}
		if readErr != nil {
			return "", &ScraperError{Msg: "read YouTube watch page body", Err: readErr}
		}
		return string(body), nil
	}
	return "", &ScraperError{Msg: fmt.Sprintf("YouTube watch page failed after %d retries", maxRetries), Err: lastErr}
}

func (e *YouTubeEngine) postContinuation(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	clientVersion string,
	continuation string,
	referer string,
	cfg models.ScrapeConfig,
) (map[string]any, error) {
	bodyMap := map[string]any{
		"context": map[string]any{
			"client": map[string]any{
				"clientName":    "WEB",
				"clientVersion": clientVersion,
				"hl":            "en",
				"gl":            "US",
			},
		},
		"continuation": continuation,
	}
	rawReq, err := json.Marshal(bodyMap)
	if err != nil {
		return nil, &ScraperError{Msg: "marshal YouTube InnerTube request", Err: err}
	}

	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawReq))
		if err != nil {
			return nil, &ScraperError{Msg: "build YouTube InnerTube request", Err: err}
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", session.DefaultUserAgent)
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		req.Header.Set("Origin", "https://www.youtube.com")
		req.Header.Set("Referer", referer)
		req.Header.Set("Cookie", "CONSENT=YES+cb")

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
			return nil, &ScraperError{Msg: "network error requesting YouTube InnerTube API", Err: err}
		}

		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		resp.Body.Close()

		if resp.StatusCode == http.StatusTooManyRequests {
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, parseRetryAfter(resp.Header.Get("Retry-After"))); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &RateLimitError{Msg: "YouTube rate-limited requests (HTTP 429). Wait a few minutes or increase --delay-min / --delay-max."}
		}
		if resp.StatusCode >= 500 {
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &ScraperError{Msg: fmt.Sprintf("YouTube server error (HTTP %d)", resp.StatusCode)}
		}
		if resp.StatusCode != http.StatusOK {
			snippet := string(bodyBytes)
			if len(snippet) > 200 {
				snippet = snippet[:200]
			}
			return nil, &ScraperError{Msg: fmt.Sprintf("unexpected HTTP %d from YouTube InnerTube API: %s", resp.StatusCode, snippet)}
		}
		if readErr != nil {
			return nil, &ScraperError{Msg: "read YouTube InnerTube response body", Err: readErr}
		}

		var data map[string]any
		if err := json.Unmarshal(bodyBytes, &data); err != nil {
			return nil, &ScraperError{Msg: "YouTube returned non-JSON response", Err: err}
		}
		return data, nil
	}

	return nil, &ScraperError{Msg: fmt.Sprintf("YouTube request failed after %d retries", maxRetries), Err: lastErr}
}
