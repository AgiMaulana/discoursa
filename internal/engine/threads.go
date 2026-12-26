package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"golang.org/x/sync/errgroup"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/parser"
	"github.com/AgiMaulana/discoursa/internal/session"
	"github.com/AgiMaulana/discoursa/internal/shortcode"
)

const (
	// ThreadsWebAppID is Meta Threads' public web app identifier.
	ThreadsWebAppID = "238260118697367"

	defaultThreadsAPIBaseURL = "https://www.threads.net/api/v1/text_feed"
)

var (
	threadsHosts = map[string]struct{}{
		"threads.net":     {},
		"www.threads.net": {},
		"threads.com":     {},
		"www.threads.com": {},
	}
	threadsUserPostRe   = regexp.MustCompile(`^/@([^/]+)/post/([A-Za-z0-9_-]{5,})/?$`)
	threadsShortRe      = regexp.MustCompile(`^/t/([A-Za-z0-9_-]{5,})/?$`)
	threadsCodeRe       = regexp.MustCompile(`^[A-Za-z0-9_-]{5,45}$`)
	threadsJSONScriptRe = regexp.MustCompile(`(?is)<script[^>]*type=["']application/json["'][^>]*>(.*?)</script>`)
)

// ThreadsSource implements Source for Meta's Threads platform (threads.net / threads.com).
type ThreadsSource struct{}

// NewThreadsSource returns the built-in Threads platform source.
func NewThreadsSource() *ThreadsSource {
	return &ThreadsSource{}
}

// Platform returns the canonical platform identifier.
func (s *ThreadsSource) Platform() models.Platform {
	return models.PlatformThreads
}

// CanHandle returns true only for explicit threads.net / threads.com post URLs.
// Bare shortcodes intentionally remain routed to Instagram during auto-detection
// for backwards compatibility; pass Platform: models.PlatformThreads to force Threads.
func (s *ThreadsSource) CanHandle(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if !looksLikeThreadsURL(trimmed) {
		return false
	}
	_, err := NormalizeThreadsTarget(trimmed)
	return err == nil
}

// ParseTarget normalizes a Threads URL or post code into a platform-agnostic Target.
func (s *ThreadsSource) ParseTarget(raw string) (Target, error) {
	return NormalizeThreadsTarget(raw)
}

// Scrape orchestrates Threads reply scraping with auto/api/browser engine selection.
func (s *ThreadsSource) Scrape(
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
	if rawTarget != "" {
		if normalized, err := NormalizeThreadsTarget(rawTarget); err == nil {
			target = normalized
		}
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

	switch engineType {
	case models.EngineAPI:
		return NewThreadsAPIEngine(activeSession).Scrape(ctx, target, cfg, onProgress)
	case models.EngineBrowser:
		return NewThreadsBrowserEngine(activeSession).Scrape(ctx, target, cfg, onProgress)
	case models.EngineAuto:
		res, err := NewThreadsAPIEngine(activeSession).Scrape(ctx, target, cfg, onProgress)
		if err == nil && res != nil && res.StopReason != "partial" {
			return res, nil
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}

		var fallbackWarning string
		if err != nil {
			fallbackWarning = fmt.Sprintf("Threads API engine failed (%v); fell back to browser interception.", err)
		} else if res != nil && res.StopReason == "partial" {
			fallbackWarning = "Threads initial page had more replies; continuing with browser interception."
		}

		browserRes, browserErr := NewThreadsBrowserEngine(activeSession).Scrape(ctx, target, cfg, onProgress)
		if browserErr != nil {
			if res != nil && len(res.Comments) > 0 {
				res.Warnings = append(res.Warnings, fmt.Sprintf("Browser pagination fallback failed (%v); returning initial page replies.", browserErr))
				return res, nil
			}
			return nil, fmt.Errorf("threads auto engine failed (api: %v; browser: %v)", err, browserErr)
		}
		if res != nil && len(res.Comments) > len(browserRes.Comments) {
			if fallbackWarning != "" {
				res.Warnings = append([]string{fallbackWarning}, res.Warnings...)
			}
			return res, nil
		}
		if fallbackWarning != "" {
			browserRes.Warnings = append([]string{fallbackWarning}, browserRes.Warnings...)
		}
		return browserRes, nil
	default:
		return nil, &ScraperError{Msg: fmt.Sprintf("unsupported engine %q", engineType)}
	}
}

func looksLikeThreadsURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return false
	}
	if !strings.Contains(lower, "://") {
		for host := range threadsHosts {
			if strings.HasPrefix(lower, host+"/") || lower == host {
				return true
			}
		}
		return false
	}
	parsed, err := url.Parse(lower)
	if err != nil {
		return false
	}
	_, ok := threadsHosts[parsed.Hostname()]
	return ok
}

// NormalizeThreadsTarget parses a Threads post URL (or bare shortcode when explicitly requested)
// into a source-agnostic Target.
func NormalizeThreadsTarget(raw string) (Target, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return Target{}, fmt.Errorf("Threads post URL or shortcode cannot be empty")
	}

	if looksLikeThreadsURL(trimmed) || strings.Contains(trimmed, "://") {
		normalized := trimmed
		if !strings.Contains(normalized, "://") {
			normalized = "https://" + normalized
		}
		parsed, err := url.Parse(normalized)
		if err != nil {
			return Target{}, fmt.Errorf("invalid Threads URL %q: %w", raw, err)
		}
		host := strings.ToLower(parsed.Hostname())
		if _, ok := threadsHosts[host]; !ok {
			return Target{}, fmt.Errorf("unsupported host %q: expected a threads.net or threads.com URL", host)
		}

		if m := threadsUserPostRe.FindStringSubmatch(parsed.Path); len(m) == 3 {
			handle := m[1]
			code := m[2]
			mediaID, err := shortcode.ToMediaID(code)
			if err != nil {
				return Target{}, err
			}
			return Target{
				Platform:     models.PlatformThreads,
				OriginalURL:  trimmed,
				CanonicalURL: fmt.Sprintf("https://www.threads.net/@%s/post/%s", handle, code),
				ID:           code,
				MediaID:      mediaID,
				Format:       "thread",
			}, nil
		}

		if m := threadsShortRe.FindStringSubmatch(parsed.Path); len(m) == 2 {
			code := m[1]
			mediaID, err := shortcode.ToMediaID(code)
			if err != nil {
				return Target{}, err
			}
			return Target{
				Platform:     models.PlatformThreads,
				OriginalURL:  trimmed,
				CanonicalURL: fmt.Sprintf("https://www.threads.net/t/%s", code),
				ID:           code,
				MediaID:      mediaID,
				Format:       "thread",
			}, nil
		}

		return Target{}, fmt.Errorf("could not extract post code from Threads URL path %q: expected /@<user>/post/<code> or /t/<code>", parsed.Path)
	}

	if threadsCodeRe.MatchString(trimmed) {
		mediaID, err := shortcode.ToMediaID(trimmed)
		if err != nil {
			return Target{}, err
		}
		return Target{
			Platform:     models.PlatformThreads,
			OriginalURL:  trimmed,
			CanonicalURL: fmt.Sprintf("https://www.threads.net/t/%s", trimmed),
			ID:           trimmed,
			MediaID:      mediaID,
			Format:       "thread",
		}, nil
	}

	return Target{}, fmt.Errorf("invalid Threads post URL or shortcode: %q", raw)
}

// ThreadsAPIEngine fetches replies from Threads' text_feed JSON API endpoint.
type ThreadsAPIEngine struct {
	Session     session.Info
	BaseURL     string
	PageBaseURL string // optional override for HTML page fetches (defaults to https://www.threads.net)
	Client      *http.Client
}

// NewThreadsAPIEngine constructs a ThreadsAPIEngine.
func NewThreadsAPIEngine(sess session.Info) *ThreadsAPIEngine {
	return &ThreadsAPIEngine{
		Session: sess,
		BaseURL: defaultThreadsAPIBaseURL,
	}
}

func (e *ThreadsAPIEngine) Name() models.EngineType { return models.EngineAPI }
func (e *ThreadsAPIEngine) RequiresAuth() bool      { return false }

func (e *ThreadsAPIEngine) httpClient(cfg models.ScrapeConfig) (*http.Client, error) {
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

func (e *ThreadsAPIEngine) buildHeaders(referer string) http.Header {
	if referer == "" {
		referer = "https://www.threads.net/"
	}
	h := make(http.Header)
	h.Set("User-Agent", session.DefaultUserAgent)
	h.Set("Accept", "*/*")
	h.Set("Accept-Language", "en-US,en;q=0.9")
	h.Set("Referer", referer)
	h.Set("X-IG-App-ID", ThreadsWebAppID)
	h.Set("X-Requested-With", "XMLHttpRequest")
	h.Set("Sec-Fetch-Dest", "empty")
	h.Set("Sec-Fetch-Mode", "cors")
	h.Set("Sec-Fetch-Site", "same-origin")
	if csrf := e.Session.CSRFToken(); csrf != "" {
		h.Set("X-CSRFToken", csrf)
	}
	if cookieHeader := e.Session.CookieHeader(); cookieHeader != "" {
		h.Set("Cookie", cookieHeader)
	}
	return h
}

// Scrape collects replies for a Threads post using cursor pagination.
func (e *ThreadsAPIEngine) Scrape(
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

	baseURL := e.BaseURL
	if baseURL == "" || baseURL == defaultThreadsAPIBaseURL {
		return e.scrapeFromPageHTML(ctx, client, target, cfg, onProgress, startTime)
	}
	headers := e.buildHeaders(target.CanonicalURL)

	dedup := parser.NewDeduplicator()
	var (
		cursor        string
		totalReported *int
		postMeta      *models.PostMetadata
		stopReason    = "completed"
	)

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if cfg.Limit > 0 && dedup.Len() >= cfg.Limit {
			stopReason = "limit_reached"
			break
		}

		endpoint := fmt.Sprintf("%s/%s/replies/", strings.TrimRight(baseURL, "/"), target.MediaID)
		if cursor != "" {
			params := url.Values{}
			params.Set("paging_token", cursor)
			endpoint += "?" + params.Encode()
		}

		payload, err := e.requestJSON(ctx, client, endpoint, headers, cfg)
		if err != nil {
			return nil, err
		}

		page, pm := ParseThreadsPayload(payload, target, cfg.IncludeReplies)
		if pm != nil {
			postMeta = mergeThreadsPostMeta(postMeta, pm)
		}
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
				Stage:         "replies",
			})
		}

		if cfg.Limit > 0 && dedup.Len() >= cfg.Limit {
			stopReason = "limit_reached"
			break
		}
		if !page.HasNextPage || page.NextCursor == "" || added == 0 {
			break
		}

		cursor = page.NextCursor
		if err := sleepJitter(ctx, cfg.DelayMin, cfg.DelayMax); err != nil {
			return nil, err
		}
	}

	if postMeta == nil {
		postMeta = &models.PostMetadata{
			Shortcode:       target.ID,
			MediaID:         target.MediaID,
			OriginalURL:     target.OriginalURL,
			Format:          target.Format,
			CollectedAt:     time.Now().UTC().Format(time.RFC3339),
			Source:          "api",
			FieldProvenance: map[string]string{},
		}
	}

	return &models.ScrapeResult{
		Platform:           string(models.PlatformThreads),
		PostURL:            target.CanonicalURL,
		OriginalURL:        target.OriginalURL,
		Shortcode:          target.ID,
		MediaID:            target.MediaID,
		EngineUsed:         string(models.EngineAPI),
		RequestLimit:       cfg.Limit,
		IncludeReplies:     cfg.IncludeReplies,
		StopReason:         stopReason,
		Comments:           dedup.ToSlice(cfg.Limit),
		TotalReportedCount: totalReported,
		ElapsedSeconds:     time.Since(startTime).Seconds(),
		PostMetadata:       postMeta,
	}, nil
}

func (e *ThreadsAPIEngine) threadsPageURL(canonicalURL, username, code string) string {
	base := strings.TrimRight(e.PageBaseURL, "/")
	if base != "" {
		if username != "" && code != "" {
			return fmt.Sprintf("%s/@%s/post/%s", base, username, code)
		}
		if code != "" {
			return fmt.Sprintf("%s/t/%s", base, code)
		}
	}
	if canonicalURL != "" {
		return canonicalURL
	}
	if username != "" && code != "" {
		return fmt.Sprintf("https://www.threads.net/@%s/post/%s", username, code)
	}
	if code != "" {
		return fmt.Sprintf("https://www.threads.net/t/%s", code)
	}
	return ""
}

func (e *ThreadsAPIEngine) fetchPageHTML(
	ctx context.Context,
	pageClient *http.Client,
	pageURL string,
	headers http.Header,
	cfg models.ScrapeConfig,
) ([]byte, error) {
	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
		if err != nil {
			return nil, &ScraperError{Msg: "build Threads page request", Err: err}
		}
		req.Header = headers.Clone()

		resp, err := pageClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = err
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &ScraperError{Msg: "network error requesting Threads page", Err: err}
		}

		b, readErr := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
		resp.Body.Close()

		if resp.StatusCode == http.StatusTooManyRequests {
			if attempt < maxRetries {
				retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
				if err := backoff(ctx, attempt, retryAfter); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &RateLimitError{
				Msg: "Threads rate-limited requests (HTTP 429). Wait a few minutes or increase --delay-min / --delay-max.",
			}
		}
		if resp.StatusCode >= 500 {
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &ScraperError{Msg: fmt.Sprintf("Threads server error (HTTP %d)", resp.StatusCode)}
		}
		if resp.StatusCode != http.StatusOK {
			return nil, &ScraperError{Msg: fmt.Sprintf("unexpected HTTP %d from Threads page", resp.StatusCode)}
		}
		if readErr != nil {
			return nil, &ScraperError{Msg: "read Threads page body", Err: readErr}
		}

		return b, nil
	}
	return nil, &ScraperError{Msg: fmt.Sprintf("Threads page request failed after %d retries", maxRetries), Err: lastErr}
}

func (e *ThreadsAPIEngine) scrapeFromPageHTML(
	ctx context.Context,
	baseClient *http.Client,
	target Target,
	cfg models.ScrapeConfig,
	onProgress models.ProgressFunc,
	startTime time.Time,
) (*models.ScrapeResult, error) {
	pageClient := &http.Client{
		Timeout:   baseClient.Timeout,
		Transport: baseClient.Transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}

	pageURL := e.threadsPageURL(target.CanonicalURL, extractThreadsHandle(target.CanonicalURL), target.ID)
	if pageURL == "" {
		pageURL = target.OriginalURL
	}

	headers := make(http.Header)
	headers.Set("User-Agent", session.DefaultUserAgent)
	headers.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	headers.Set("Accept-Language", "en-US,en;q=0.9")
	headers.Set("Sec-Fetch-Mode", "navigate")
	headers.Set("Sec-Fetch-Dest", "document")
	if cookieHeader := e.Session.CookieHeader(); cookieHeader != "" {
		headers.Set("Cookie", cookieHeader)
	}

	bodyBytes, err := e.fetchPageHTML(ctx, pageClient, pageURL, headers, cfg)
	if err != nil {
		return nil, err
	}

	page, postMeta, subthreads := parseThreadsHTMLDetailed(string(bodyBytes), target, "", cfg.IncludeReplies)
	if postMeta == nil {
		postMeta = &models.PostMetadata{
			Shortcode:       target.ID,
			MediaID:         target.MediaID,
			OriginalURL:     target.OriginalURL,
			Format:          target.Format,
			CollectedAt:     time.Now().UTC().Format(time.RFC3339),
			Source:          "api",
			FieldProvenance: map[string]string{},
		}
	}

	dedup := parser.NewDeduplicator()
	dedup.AddMany(page.Comments)

	if onProgress != nil {
		tr := 0
		if page.TotalCount != nil {
			tr = *page.TotalCount
		}
		onProgress(models.ProgressEvent{
			ScrapedCount:  dedup.Len(),
			TotalReported: tr,
			Stage:         "replies",
		})
	}

	var warnings []string

	// Expand truncated/collapsed nested sub-threads when IncludeReplies is enabled.
	if cfg.IncludeReplies && len(subthreads) > 0 && (cfg.Limit <= 0 || dedup.Len() < cfg.Limit) {
		var mu sync.Mutex
		visited := map[string]bool{
			target.MediaID: true,
			target.ID:      true,
		}
		concurrency := cfg.Concurrency
		if concurrency < 1 {
			concurrency = 1
		}

		const maxSubthreadDepth = 3
		frontier := subthreads
		for depth := 0; depth < maxSubthreadDepth && len(frontier) > 0; depth++ {
			mu.Lock()
			reached := cfg.Limit > 0 && dedup.Len() >= cfg.Limit
			mu.Unlock()
			if reached {
				break
			}

			var batch []threadsSubthreadCandidate
			for _, cand := range frontier {
				if cand.ID == "" || cand.Code == "" || visited[cand.ID] || visited[cand.Code] {
					continue
				}
				visited[cand.ID] = true
				visited[cand.Code] = true
				batch = append(batch, cand)
			}
			if len(batch) == 0 {
				break
			}

			var nextFrontier []threadsSubthreadCandidate
			g, gctx := errgroup.WithContext(ctx)
			g.SetLimit(concurrency)

			for _, cand := range batch {
				cand := cand
				g.Go(func() error {
					if err := gctx.Err(); err != nil {
						return err
					}
					mu.Lock()
					reached := cfg.Limit > 0 && dedup.Len() >= cfg.Limit
					mu.Unlock()
					if reached {
						return nil
					}

					subURL := e.threadsPageURL("", cand.Username, cand.Code)
					if subURL == "" {
						return nil
					}
					subBody, fetchErr := e.fetchPageHTML(gctx, pageClient, subURL, headers, cfg)
					if fetchErr != nil {
						if errors.Is(fetchErr, context.Canceled) || errors.Is(fetchErr, context.DeadlineExceeded) {
							return fetchErr
						}
						mu.Lock()
						warnings = append(warnings, fmt.Sprintf("Skipped nested replies for %s: %v", cand.Code, fetchErr))
						mu.Unlock()
						return nil
					}

					subTarget := Target{
						Platform:     models.PlatformThreads,
						ID:           cand.Code,
						MediaID:      cand.ID,
						OriginalURL:  target.OriginalURL,
						CanonicalURL: target.CanonicalURL,
						Format:       target.Format,
					}
					subPage, _, deeper := parseThreadsHTMLDetailed(string(subBody), subTarget, cand.ID, true)
					for i := range subPage.Comments {
						subPage.Comments[i].PostShortcode = target.ID
						subPage.Comments[i].PostURL = target.CanonicalURL
						if subPage.Comments[i].ParentID == "" {
							subPage.Comments[i].ParentID = cand.ID
							subPage.Comments[i].IsReply = true
						}
					}

					mu.Lock()
					added := dedup.AddMany(subPage.Comments)
					count := dedup.Len()
					nextFrontier = append(nextFrontier, deeper...)
					mu.Unlock()

					if added > 0 && onProgress != nil {
						tr := 0
						if page.TotalCount != nil {
							tr = *page.TotalCount
						}
						onProgress(models.ProgressEvent{
							ScrapedCount:  count,
							TotalReported: tr,
							Stage:         "replies",
						})
					}

					if err := sleepJitter(gctx, cfg.DelayMin, cfg.DelayMax); err != nil {
						return err
					}
					return nil
				})
			}

			if err := g.Wait(); err != nil {
				return nil, err
			}
			frontier = nextFrontier
		}
	}

	comments := dedup.ToSlice(cfg.Limit)

	stopReason := "completed"
	if cfg.Limit > 0 && len(comments) >= cfg.Limit {
		stopReason = "limit_reached"
	} else if page.HasNextPage {
		stopReason = "partial"
	}

	return &models.ScrapeResult{
		Platform:           string(models.PlatformThreads),
		PostURL:            target.CanonicalURL,
		OriginalURL:        target.OriginalURL,
		Shortcode:          target.ID,
		MediaID:            target.MediaID,
		EngineUsed:         string(models.EngineAPI),
		RequestLimit:       cfg.Limit,
		IncludeReplies:     cfg.IncludeReplies,
		StopReason:         stopReason,
		Comments:           comments,
		TotalReportedCount: page.TotalCount,
		ElapsedSeconds:     time.Since(startTime).Seconds(),
		Warnings:           warnings,
		PostMetadata:       postMeta,
	}, nil
}

func (e *ThreadsAPIEngine) requestJSON(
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
			return nil, &ScraperError{Msg: "build Threads request", Err: err}
		}
		req.Header = headers.Clone()

		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = err
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &ScraperError{Msg: "network error requesting Threads API", Err: err}
		}

		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		resp.Body.Close()

		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc := resp.Header.Get("Location")
			if loc == "" {
				loc = "login"
			}
			return nil, &AuthenticationError{
				Msg: fmt.Sprintf("Threads redirected to %q. Run `discoursa login` or use `--engine browser`.", loc),
			}
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, &AuthenticationError{
				Msg: fmt.Sprintf("Threads API returned HTTP %d. Try `--engine browser` or provide a valid session.", resp.StatusCode),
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
				Msg: "Threads rate-limited requests (HTTP 429). Wait a few minutes or increase --delay-min / --delay-max.",
			}
		}
		if resp.StatusCode >= 500 {
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &ScraperError{Msg: fmt.Sprintf("Threads server error (HTTP %d)", resp.StatusCode)}
		}
		if resp.StatusCode != http.StatusOK {
			snippet := string(bodyBytes)
			if len(snippet) > 200 {
				snippet = snippet[:200]
			}
			return nil, &ScraperError{Msg: fmt.Sprintf("unexpected HTTP %d from Threads API: %s", resp.StatusCode, snippet)}
		}
		if readErr != nil {
			return nil, &ScraperError{Msg: "read Threads response body", Err: readErr}
		}

		var data map[string]any
		if err := json.Unmarshal(bodyBytes, &data); err != nil {
			return nil, &ScraperError{Msg: "Threads returned non-JSON response (possible login wall or challenge)", Err: err}
		}
		if reqLogin, _ := data["require_login"].(bool); reqLogin || data["message"] == "login_required" {
			return nil, &AuthenticationError{
				Msg: "Threads requires login for this endpoint. Use `--engine browser` or provide a session.",
			}
		}
		return data, nil
	}

	return nil, &ScraperError{Msg: fmt.Sprintf("Threads request failed after %d retries", maxRetries), Err: lastErr}
}

// ThreadsBrowserEngine intercepts Threads GraphQL / text_feed JSON responses using system Chrome CDP.
type ThreadsBrowserEngine struct {
	Session session.Info
}

// NewThreadsBrowserEngine constructs a ThreadsBrowserEngine backed by system Chrome/Edge CDP.
func NewThreadsBrowserEngine(sess session.Info) *ThreadsBrowserEngine {
	return &ThreadsBrowserEngine{Session: sess}
}

func (e *ThreadsBrowserEngine) Name() models.EngineType { return models.EngineBrowser }
func (e *ThreadsBrowserEngine) RequiresAuth() bool      { return false }

func (e *ThreadsBrowserEngine) Scrape(
	ctx context.Context,
	target Target,
	cfg models.ScrapeConfig,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	browserPath := FindSystemBrowser()
	if browserPath == "" {
		return nil, &ScraperError{
			Msg: "No Chromium-based browser found (Chrome, Edge, Brave, Arc, or Chromium) for --engine browser.",
		}
	}

	startTime := time.Now()
	tmpProfile, err := os.MkdirTemp("", "threads-scraper-browser-*")
	if err != nil {
		return nil, &ScraperError{Msg: "create temporary browser profile", Err: err}
	}
	defer os.RemoveAll(tmpProfile)

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(browserPath),
		chromedp.UserDataDir(tmpProfile),
		chromedp.Flag("headless", !cfg.Headed),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.UserAgent(session.DefaultUserAgent),
		chromedp.WindowSize(1280, 900),
	)
	if cfg.Proxy != "" {
		opts = append(opts, chromedp.ProxyServer(cfg.Proxy))
	}

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelAlloc()

	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx)
	defer cancelBrowser()

	dedup := parser.NewDeduplicator()
	var (
		mu            sync.Mutex
		totalReported *int
		warnings      []string
		postMeta      *models.PostMetadata
		pendingReqs   = make(map[network.RequestID]string)
		newDataCh     = make(chan struct{}, 1)
	)

	notifyNewData := func() {
		select {
		case newDataCh <- struct{}{}:
		default:
		}
	}

	_ = chromedp.Listen(browserCtx, func(ev any) {
		switch msg := ev.(type) {
		case *network.EventResponseReceived:
			u := msg.Response.URL
			if !(strings.Contains(u, "/api/graphql") || strings.Contains(u, "graphql/query") || strings.Contains(u, "/api/v1/text_feed/")) {
				return
			}
			if msg.Response.Status != 200 {
				return
			}
			ct := strings.ToLower(msg.Response.MimeType)
			if !strings.Contains(ct, "json") && !strings.Contains(ct, "javascript") {
				return
			}
			mu.Lock()
			pendingReqs[msg.RequestID] = u
			mu.Unlock()

		case *network.EventLoadingFinished:
			mu.Lock()
			_, tracked := pendingReqs[msg.RequestID]
			if tracked {
				delete(pendingReqs, msg.RequestID)
			}
			mu.Unlock()
			if !tracked {
				return
			}

			reqID := msg.RequestID
			go func() {
				bodyRes, err := chromedp.Call(browserCtx, network.GetResponseBody, network.GetResponseBodyParams{
					RequestID: reqID,
				})
				if err != nil || len(bodyRes.Body) == 0 {
					return
				}

				rawText := strings.TrimPrefix(string(bodyRes.Body), "for (;;);")
				var payload map[string]any
				if err := json.Unmarshal([]byte(rawText), &payload); err != nil {
					return
				}

				page, pm := ParseThreadsPayload(payload, target, cfg.IncludeReplies)
				if len(page.Comments) == 0 {
					page = parser.ExtractCommentsFromPayload(payload, target.ID, target.CanonicalURL, cfg.IncludeReplies)
				}

				mu.Lock()
				if pm != nil {
					postMeta = mergeThreadsPostMeta(postMeta, pm)
				}
				if page.TotalCount != nil && totalReported == nil {
					v := *page.TotalCount
					totalReported = &v
				}
				added := dedup.AddMany(page.Comments)
				count := dedup.Len()
				tr := 0
				if totalReported != nil {
					tr = *totalReported
				}
				mu.Unlock()

				if added > 0 {
					notifyNewData()
					if onProgress != nil {
						onProgress(models.ProgressEvent{
							ScrapedCount:  count,
							TotalReported: tr,
							Stage:         "browser",
						})
					}
				}
			}()
		}
	})

	if _, err := chromedp.Call(browserCtx, network.Enable, network.EnableParams{}); err != nil {
		return nil, &ScraperError{Msg: "enable CDP network tracking", Err: err}
	}

	if e.Session.IsAuthenticated() {
		expiry := cdp.TimeSinceEpoch(time.Now().Add(30 * 24 * time.Hour).Unix())
		for _, domain := range []string{".threads.net", ".threads.com"} {
			for name, val := range e.Session.Cookies {
				if name == "" || val == "" {
					continue
				}
				_, _ = chromedp.Call(browserCtx, network.SetCookie, network.SetCookieParams{
					Name:    name,
					Value:   val,
					Domain:  domain,
					Path:    "/",
					Expires: expiry,
				})
			}
		}
	}

	if err := chromedp.Do(browserCtx, chromedp.Navigate(target.CanonicalURL)); err != nil {
		return nil, &ScraperError{Msg: "navigate to Threads post", Err: err}
	}

	if err := sleepContext(ctx, 2500*time.Millisecond); err != nil {
		return nil, err
	}

	// Extract SSR preloaded Relay JSON scripts embedded in the initial HTML DOM.
	if scripts, evalErr := chromedp.Run(browserCtx, chromedp.Evaluate[[]string](
		`Array.from(document.querySelectorAll('script[type="application/json"]')).map(s => s.textContent || '')`,
	)); evalErr == nil && len(scripts) > 0 {
		for _, rawScript := range scripts {
			if !strings.Contains(rawScript, "direct_replies") &&
				!strings.Contains(rawScript, "reply_threads") &&
				!strings.Contains(rawScript, "containing_thread") &&
				(target.ID == "" || !strings.Contains(rawScript, target.ID)) {
				continue
			}
			var payload map[string]any
			if err := json.Unmarshal([]byte(rawScript), &payload); err != nil {
				continue
			}
			page, pm := ParseThreadsPayload(payload, target, cfg.IncludeReplies)
			mu.Lock()
			if pm != nil {
				postMeta = mergeThreadsPostMeta(postMeta, pm)
			}
			if page.TotalCount != nil && totalReported == nil {
				v := *page.TotalCount
				totalReported = &v
			}
			added := dedup.AddMany(page.Comments)
			count := dedup.Len()
			tr := 0
			if totalReported != nil {
				tr = *totalReported
			}
			mu.Unlock()
			if added > 0 && onProgress != nil {
				onProgress(models.ProgressEvent{
					ScrapedCount:  count,
					TotalReported: tr,
					Stage:         "browser",
				})
			}
		}
	}

	const maxStagnantRounds = 6
	stagnant := 0
	for stagnant < maxStagnantRounds {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		mu.Lock()
		reached := cfg.Limit > 0 && dedup.Len() >= cfg.Limit
		mu.Unlock()
		if reached {
			break
		}

		_, _ = chromedp.Run(browserCtx, chromedp.Evaluate[chromedp.Void](threadsBrowserInteractionJS(cfg.IncludeReplies)))

		waitTimer := time.NewTimer(2500 * time.Millisecond)
		gotNew := false
		select {
		case <-ctx.Done():
			waitTimer.Stop()
			return nil, ctx.Err()
		case <-newDataCh:
			waitTimer.Stop()
			gotNew = true
		case <-waitTimer.C:
		}

		if gotNew {
			stagnant = 0
		} else {
			stagnant++
		}
		if err := sleepJitter(ctx, cfg.DelayMin, cfg.DelayMax); err != nil {
			return nil, err
		}
	}

	mu.Lock()
	comments := dedup.ToSlice(cfg.Limit)
	tr := totalReported
	warnCopy := append([]string(nil), warnings...)
	pmCopy := postMeta
	mu.Unlock()

	stopReason := "completed"
	if cfg.Limit > 0 && len(comments) >= cfg.Limit {
		stopReason = "limit_reached"
	}
	if len(comments) == 0 {
		warnCopy = append(warnCopy, "No replies were intercepted from Threads in browser mode.")
		stopReason = "partial"
	}

	return &models.ScrapeResult{
		Platform:           string(models.PlatformThreads),
		PostURL:            target.CanonicalURL,
		OriginalURL:        target.OriginalURL,
		Shortcode:          target.ID,
		MediaID:            target.MediaID,
		EngineUsed:         string(models.EngineBrowser),
		RequestLimit:       cfg.Limit,
		IncludeReplies:     cfg.IncludeReplies,
		StopReason:         stopReason,
		Comments:           comments,
		TotalReportedCount: tr,
		ElapsedSeconds:     time.Since(startTime).Seconds(),
		Warnings:           warnCopy,
		PostMetadata:       pmCopy,
	}, nil
}

type threadsSubthreadCandidate struct {
	ID       string
	Code     string
	Username string
}

// ParseThreadsPayload extracts replies and optional root post metadata from Threads
// REST/text_feed JSON or GraphQL responses containing `containing_thread` / `reply_threads`.
func ParseThreadsPayload(payload map[string]any, target Target, includeNested bool) (parser.ParsedPage, *models.PostMetadata) {
	page, postMeta, _ := parseThreadsPayloadDetailed(payload, target, "", includeNested)
	return page, postMeta
}

func parseThreadsPayloadDetailed(payload map[string]any, target Target, defaultParentID string, includeNested bool) (parser.ParsedPage, *models.PostMetadata, []threadsSubthreadCandidate) {
	var page parser.ParsedPage
	if payload == nil {
		return page, nil, nil
	}

	dedup := parser.NewDeduplicator()
	var postMeta *models.PostMetadata
	var subthreads []threadsSubthreadCandidate
	seenSub := make(map[string]bool)

	recordSubthread := func(post map[string]any, comment *models.Comment, inlineChildren int) {
		if !includeNested || comment == nil || comment.ReplyCount <= inlineChildren {
			return
		}
		code := strings.TrimSpace(threadsAsString(post["code"]))
		if code == "" || seenSub[comment.ID] {
			return
		}
		seenSub[comment.ID] = true
		subthreads = append(subthreads, threadsSubthreadCandidate{
			ID:       comment.ID,
			Code:     code,
			Username: comment.Username,
		})
	}

	// Search recursively for containing_thread / reply_threads / direct_replies / media / paging_tokens
	var walk func(node any, activeParentID string)
	walk = func(node any, activeParentID string) {
		switch v := node.(type) {
		case []any:
			for _, elem := range v {
				walk(elem, activeParentID)
			}
		case map[string]any:
			if ct, ok := v["containing_thread"].(map[string]any); ok {
				items := extractThreadItems(ct)
				if len(items) > 0 && postMeta == nil {
					postMeta = parseThreadsPostMeta(items[0], target)
					if page.TotalCount == nil && postMeta != nil && postMeta.CommentCount != nil {
						c := *postMeta.CommentCount
						page.TotalCount = &c
					}
				}
			}

			// Current Threads Relay schema: data.media for root post metadata or sub-thread root
			if media, ok := v["media"].(map[string]any); ok {
				mediaCode := threadsAsString(media["code"])
				mediaPK := threadsAsString(media["pk"])
				isTargetMedia := (target.ID != "" && mediaCode == target.ID) ||
					(target.MediaID != "" && mediaPK == target.MediaID)
				if isTargetMedia || (postMeta == nil && media["caption"] != nil && media["user"] != nil) {
					if pm := parseThreadsPostMeta(media, target); pm != nil {
						postMeta = mergeThreadsPostMeta(postMeta, pm)
						if page.TotalCount == nil && postMeta.CommentCount != nil {
							c := *postMeta.CommentCount
							page.TotalCount = &c
						}
					}
				}
				// If this media block belongs to a child reply rather than the root target,
				// any direct_replies nested inside it are replies to this mediaPK.
				if !isTargetMedia && mediaPK != "" && (target.MediaID != "" || target.ID != "") {
					if includeNested {
						walk(media, mediaPK)
					}
					// Continue walking sibling keys in v, but skip re-walking "media".
					for k, child := range v {
						if k == "media" || k == "containing_thread" || k == "reply_threads" || k == "direct_replies" || k == "paging_tokens" || k == "relatedPosts" || k == "related_posts" {
							continue
						}
						switch child.(type) {
						case map[string]any, []any:
							walk(child, activeParentID)
						}
					}
					return
				}
			}

			// Current Threads Relay schema: text_post_app_info.direct_replies.edges[*].node.posts.edges[*].node
			if dr, ok := v["direct_replies"].(map[string]any); ok {
				if pi, ok := dr["page_info"].(map[string]any); ok {
					if hasNext, _ := pi["has_next_page"].(bool); hasNext {
						page.HasNextPage = true
					}
					if endCur := threadsAsString(pi["end_cursor"]); endCur != "" && page.NextCursor == "" {
						page.NextCursor = endCur
					}
				}
				if edges, ok := dr["edges"].([]any); ok {
					for _, edgeAny := range edges {
						edgeMap, ok := edgeAny.(map[string]any)
						if !ok {
							continue
						}
						nodeMap, ok := edgeMap["node"].(map[string]any)
						if !ok {
							continue
						}
						posts := extractDirectReplyPosts(nodeMap)
						if len(posts) == 0 {
							continue
						}
						rootComment := parseThreadsItemAsComment(posts[0], target, activeParentID)
						if rootComment == nil {
							continue
						}
						if (target.ID != "" && threadsAsString(posts[0]["code"]) == target.ID) ||
							(target.MediaID != "" && rootComment.ID == target.MediaID) {
							continue
						}
						dedup.Add(*rootComment)
						inlineDirectChildren := 0
						if len(posts) > 1 {
							inlineDirectChildren = 1
						}
						recordSubthread(posts[0], rootComment, inlineDirectChildren)
						if includeNested && len(posts) > 1 {
							prevComment := rootComment
							for idx, childItem := range posts[1:] {
								parentForChild := rootComment.ID
								if prevComment != nil && prevComment.ID != rootComment.ID {
									if info, ok := childItem["text_post_app_info"].(map[string]any); ok {
										if rta, ok := info["reply_to_author"].(map[string]any); ok {
											if strings.EqualFold(threadsAsString(rta["username"]), prevComment.Username) {
												parentForChild = prevComment.ID
											}
										}
									}
								}
								if child := parseThreadsItemAsComment(childItem, target, parentForChild); child != nil {
									dedup.Add(*child)
									hasNextInline := idx < len(posts)-2
									childInline := 0
									if hasNextInline {
										childInline = 1
									}
									recordSubthread(childItem, child, childInline)
									prevComment = child
								}
							}
						}
					}
				}
			}

			if rt, ok := v["reply_threads"].([]any); ok {
				for _, threadAny := range rt {
					threadMap, ok := threadAny.(map[string]any)
					if !ok {
						continue
					}
					items := extractThreadItems(threadMap)
					if len(items) == 0 {
						continue
					}
					rootComment := parseThreadsItemAsComment(items[0], target, activeParentID)
					if rootComment == nil {
						continue
					}
					dedup.Add(*rootComment)
					inlineDirectChildren := 0
					if len(items) > 1 {
						inlineDirectChildren = 1
					}
					recordSubthread(items[0], rootComment, inlineDirectChildren)
					if includeNested && len(items) > 1 {
						for idx, childItem := range items[1:] {
							if child := parseThreadsItemAsComment(childItem, target, rootComment.ID); child != nil {
								dedup.Add(*child)
								childInline := 0
								if idx < len(items)-2 {
									childInline = 1
								}
								recordSubthread(childItem, child, childInline)
							}
						}
					}
				}
			}

			// Pagination tokens
			if tokens, ok := v["paging_tokens"].(map[string]any); ok {
				if cur := threadsAsString(tokens["downwards"]); cur != "" && page.NextCursor == "" {
					page.NextCursor = cur
					page.HasNextPage = true
				}
			}
			if cur := threadsAsString(v["next_max_id"]); cur != "" && page.NextCursor == "" {
				page.NextCursor = cur
				page.HasNextPage = true
			}
			if cur := threadsAsString(v["next_min_id"]); cur != "" && page.NextCursor == "" {
				page.NextCursor = cur
				page.HasNextPage = true
			}
			if pi, ok := v["page_info"].(map[string]any); ok {
				if hasNext, _ := pi["has_next_page"].(bool); hasNext {
					page.HasNextPage = true
				}
				if endCur := threadsAsString(pi["end_cursor"]); endCur != "" && page.NextCursor == "" {
					page.NextCursor = endCur
				}
			}

			for k, child := range v {
				if k == "containing_thread" || k == "reply_threads" || k == "direct_replies" || k == "paging_tokens" || k == "relatedPosts" || k == "related_posts" {
					continue
				}
				switch child.(type) {
				case map[string]any, []any:
					walk(child, activeParentID)
				}
			}
		}
	}

	walk(payload, defaultParentID)
	page.Comments = dedup.ToSlice(0)
	return page, postMeta, subthreads
}

// ParseThreadsHTML extracts replies and root post metadata from SSR <script type="application/json">
// Relay preloader blocks embedded in a Threads post HTML page.
func ParseThreadsHTML(html string, target Target, includeNested bool) (parser.ParsedPage, *models.PostMetadata) {
	page, postMeta, _ := parseThreadsHTMLDetailed(html, target, "", includeNested)
	return page, postMeta
}

func parseThreadsHTMLDetailed(html string, target Target, defaultParentID string, includeNested bool) (parser.ParsedPage, *models.PostMetadata, []threadsSubthreadCandidate) {
	var merged parser.ParsedPage
	dedup := parser.NewDeduplicator()
	var postMeta *models.PostMetadata
	var allSubthreads []threadsSubthreadCandidate
	seenSub := make(map[string]bool)

	matches := threadsJSONScriptRe.FindAllStringSubmatch(html, -1)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		raw := strings.TrimSpace(m[1])
		if raw == "" {
			continue
		}
		if !strings.Contains(raw, "direct_replies") &&
			!strings.Contains(raw, "reply_threads") &&
			!strings.Contains(raw, "containing_thread") &&
			(target.ID == "" || !strings.Contains(raw, target.ID)) {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(raw), &payload); err != nil {
			continue
		}
		page, pm, subs := parseThreadsPayloadDetailed(payload, target, defaultParentID, includeNested)
		if pm != nil {
			postMeta = mergeThreadsPostMeta(postMeta, pm)
		}
		if page.TotalCount != nil && merged.TotalCount == nil {
			v := *page.TotalCount
			merged.TotalCount = &v
		}
		if page.HasNextPage {
			merged.HasNextPage = true
		}
		if page.NextCursor != "" && merged.NextCursor == "" {
			merged.NextCursor = page.NextCursor
		}
		dedup.AddMany(page.Comments)
		for _, sub := range subs {
			if !seenSub[sub.ID] {
				seenSub[sub.ID] = true
				allSubthreads = append(allSubthreads, sub)
			}
		}
	}

	merged.Comments = dedup.ToSlice(0)
	return merged, postMeta, allSubthreads
}

func extractDirectReplyPosts(node map[string]any) []map[string]any {
	if postsMap, ok := node["posts"].(map[string]any); ok {
		if edges, ok := postsMap["edges"].([]any); ok {
			var out []map[string]any
			for _, peAny := range edges {
				peMap, ok := peAny.(map[string]any)
				if !ok {
					continue
				}
				if post, ok := peMap["node"].(map[string]any); ok && post != nil {
					out = append(out, post)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return extractThreadItems(node)
}

func extractThreadItems(thread map[string]any) []map[string]any {
	rawItems, ok := thread["thread_items"].([]any)
	if !ok {
		return nil
	}
	var out []map[string]any
	for _, itemAny := range rawItems {
		itemMap, ok := itemAny.(map[string]any)
		if !ok {
			continue
		}
		if post, ok := itemMap["post"].(map[string]any); ok && post != nil {
			out = append(out, post)
		} else {
			out = append(out, itemMap)
		}
	}
	return out
}

func parseThreadsItemAsComment(post map[string]any, target Target, parentID string) *models.Comment {
	if post == nil {
		return nil
	}
	id := threadsAsString(post["pk"])
	if id == "" {
		id = threadsAsString(post["id"])
	}
	if id == "" {
		return nil
	}

	text := ""
	if capMap, ok := post["caption"].(map[string]any); ok && capMap != nil {
		text = strings.TrimSpace(threadsAsString(capMap["text"]))
	}
	if text == "" {
		text = strings.TrimSpace(threadsAsString(post["text"]))
	}
	if text == "" {
		return nil
	}

	var username, fullName, userID string
	var isVerified bool
	if user, ok := post["user"].(map[string]any); ok && user != nil {
		username = strings.TrimSpace(threadsAsString(user["username"]))
		fullName = strings.TrimSpace(threadsAsString(user["full_name"]))
		userID = threadsAsString(user["pk"])
		if userID == "" {
			userID = threadsAsString(user["id"])
		}
		isVerified, _ = user["is_verified"].(bool)
	}

	ts := threadsAsInt64(post["taken_at"])
	if ts == 0 {
		ts = threadsAsInt64(post["created_at"])
	}

	likeCount := threadsAsInt(post["like_count"])
	replyCount := 0
	if info, ok := post["text_post_app_info"].(map[string]any); ok && info != nil {
		replyCount = threadsAsInt(info["direct_reply_count"])
	}

	return &models.Comment{
		ID:                 id,
		ParentID:           parentID,
		IsReply:            parentID != "",
		Username:           username,
		FullName:           fullName,
		UserID:             userID,
		IsVerified:         isVerified,
		Text:               text,
		CreatedAt:          models.FormatTimestamp(ts),
		CreatedAtTimestamp: ts,
		LikeCount:          likeCount,
		ReplyCount:         replyCount,
		PostShortcode:      target.ID,
		PostURL:            target.CanonicalURL,
	}
}

func parseThreadsPostMeta(post map[string]any, target Target) *models.PostMetadata {
	if post == nil {
		return nil
	}
	pm := &models.PostMetadata{
		Shortcode:       target.ID,
		MediaID:         target.MediaID,
		OriginalURL:     target.OriginalURL,
		Format:          "thread",
		CollectedAt:     time.Now().UTC().Format(time.RFC3339),
		Source:          "api",
		FieldProvenance: map[string]string{},
	}
	if capMap, ok := post["caption"].(map[string]any); ok && capMap != nil {
		pm.Caption = strings.TrimSpace(threadsAsString(capMap["text"]))
	}
	if user, ok := post["user"].(map[string]any); ok && user != nil {
		if h := strings.TrimSpace(threadsAsString(user["username"])); h != "" {
			pm.AuthorHandle = h
		}
		pm.AuthorFullName = strings.TrimSpace(threadsAsString(user["full_name"]))
		pm.AuthorUserID = threadsAsString(user["pk"])
		pm.AuthorVerified, _ = user["is_verified"].(bool)
	}
	if ts := threadsAsInt64(post["taken_at"]); ts > 0 {
		pm.PublishedAtTimestamp = ts
		pm.PublishedAt = models.FormatTimestamp(ts)
	}
	if _, ok := post["like_count"]; ok {
		lc := threadsAsInt(post["like_count"])
		pm.LikeCount = &lc
	}
	if info, ok := post["text_post_app_info"].(map[string]any); ok && info != nil {
		if _, ok := info["direct_reply_count"]; ok {
			rc := threadsAsInt(info["direct_reply_count"])
			pm.CommentCount = &rc
		}
	}
	return pm
}

func mergeThreadsPostMeta(dst, src *models.PostMetadata) *models.PostMetadata {
	if dst == nil {
		return src
	}
	if src == nil {
		return dst
	}
	if dst.Caption == "" {
		dst.Caption = src.Caption
	}
	if dst.AuthorHandle == "" {
		dst.AuthorHandle = src.AuthorHandle
	}
	if dst.LikeCount == nil {
		dst.LikeCount = src.LikeCount
	}
	if dst.CommentCount == nil {
		dst.CommentCount = src.CommentCount
	}
	return dst
}

func threadsBrowserInteractionJS(includeReplies bool) string {
	repliesFlag := "false"
	if includeReplies {
		repliesFlag = "true"
	}
	return fmt.Sprintf(`(() => {
		const clickByText = (texts) => {
			const btns = Array.from(document.querySelectorAll('button, [role="button"], span'));
			for (const el of btns) {
				const t = (el.textContent || '').trim().toLowerCase();
				if (t.length === 0 || t.length > 60) continue;
				for (const target of texts) {
					if (t === target || t.includes(target)) {
						el.click();
						return true;
					}
				}
			}
			return false;
		};
		clickByText(['not now', 'continue without', 'decline optional cookies']);
		if (%s) {
			const replyRe = /^(view|show|see)\s+(all\s+)?(\d+\s+)?(more\s+)?repl(y|ies)/i;
			const countRe = /^\d+\s+repl(y|ies)$/i;
			let clicked = 0;
			const candidates = Array.from(document.querySelectorAll('button, [role="button"], span, a'));
			for (const el of candidates) {
				if (clicked >= 3) break;
				if (el.dataset && el.dataset.discoursaClicked) continue;
				const t = (el.textContent || '').trim();
				if (t.length === 0 || t.length > 60) continue;
				if (replyRe.test(t) || countRe.test(t)) {
					if (el.dataset) el.dataset.discoursaClicked = '1';
					el.click();
					clicked++;
				}
			}
		}
		window.scrollBy(0, 1000);
	})()`, repliesFlag)
}

func threadsAsString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	default:
		return fmt.Sprint(v)
	}
}

func threadsAsInt(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	default:
		return 0
	}
}

func threadsAsInt64(v any) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case int:
		return int64(t)
	case float64:
		return int64(t)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n
	default:
		return 0
	}
}

func extractThreadsHandle(canonicalURL string) string {
	parsed, err := url.Parse(canonicalURL)
	if err != nil {
		return ""
	}
	if m := threadsUserPostRe.FindStringSubmatch(parsed.Path); m != nil {
		return m[1]
	}
	return ""
}
