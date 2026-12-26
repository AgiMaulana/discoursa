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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"golang.org/x/sync/errgroup"

	"github.com/AgiMaulana/discoursa/internal/browser"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/parser"
	"github.com/AgiMaulana/discoursa/internal/session"
)

const defaultTikTokAPIBaseURL = "https://www.tiktok.com/api/comment"

// TikTokSource implements Source for TikTok videos and photo posts.
type TikTokSource struct {
	BaseURL string
	Client  *http.Client
}

// NewTikTokSource constructs a new TikTok Source.
func NewTikTokSource() *TikTokSource {
	return &TikTokSource{
		BaseURL: defaultTikTokAPIBaseURL,
	}
}

func (s *TikTokSource) Platform() models.Platform {
	return models.PlatformTikTok
}

func (s *TikTokSource) CanHandle(rawURL string) bool {
	return isTikTokHost(rawURL)
}

func (s *TikTokSource) ParseTarget(rawURL string) (Target, error) {
	return normalizeTikTokURL(rawURL)
}

func (s *TikTokSource) Scrape(
	ctx context.Context,
	target Target,
	cfg models.ScrapeConfig,
	sess *session.Info,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	var cookies map[string]string
	if sess != nil && len(sess.Cookies) > 0 {
		cookies = sess.Cookies
	} else if envSid := strings.TrimSpace(os.Getenv("TIKTOK_SESSION_ID")); envSid != "" {
		cookies = map[string]string{"sessionid": envSid}
	}

	apiEngine := &TikTokAPIEngine{
		Cookies: cookies,
		BaseURL: s.BaseURL,
		Client:  s.Client,
	}

	if isTikTokShortURL(target.CanonicalURL) {
		httpClient, err := apiEngine.httpClient(cfg)
		if err != nil {
			return nil, err
		}
		resolved, err := resolveTikTokShortURL(ctx, httpClient, target.CanonicalURL)
		if err != nil {
			return nil, err
		}
		target = resolved
	}

	engineType := cfg.Engine
	if engineType == "" {
		engineType = models.EngineAuto
	}

	switch engineType {
	case models.EngineAPI:
		return apiEngine.Scrape(ctx, target, cfg, onProgress)

	case models.EngineBrowser:
		return (&TikTokBrowserEngine{Cookies: cookies}).Scrape(ctx, target, cfg, onProgress)

	case models.EngineAuto:
		res, err := apiEngine.Scrape(ctx, target, cfg, onProgress)
		if err == nil {
			return res, nil
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		fallbackWarning := fmt.Sprintf("TikTok API engine failed (%v); fell back to browser engine.", err)
		bRes, bErr := (&TikTokBrowserEngine{Cookies: cookies}).Scrape(ctx, target, cfg, onProgress)
		if bErr != nil {
			return nil, bErr
		}
		bRes.Warnings = append([]string{fallbackWarning}, bRes.Warnings...)
		return bRes, nil

	default:
		return nil, &ScraperError{Msg: fmt.Sprintf("unsupported engine %q (expected auto, api, or browser)", engineType)}
	}
}

// TikTokAPIEngine scrapes TikTok comments via TikTok's web JSON endpoints.
type TikTokAPIEngine struct {
	Cookies map[string]string
	BaseURL string
	Client  *http.Client
}

func (e *TikTokAPIEngine) httpClient(cfg models.ScrapeConfig) (*http.Client, error) {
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

func (e *TikTokAPIEngine) buildHeaders(referer string) http.Header {
	if referer == "" {
		referer = "https://www.tiktok.com/"
	}
	h := make(http.Header)
	h.Set("User-Agent", session.DefaultUserAgent)
	h.Set("Accept", "application/json, text/plain, */*")
	h.Set("Accept-Language", "en-US,en;q=0.9")
	h.Set("Referer", referer)
	h.Set("Sec-Fetch-Dest", "empty")
	h.Set("Sec-Fetch-Mode", "cors")
	h.Set("Sec-Fetch-Site", "same-origin")
	if len(e.Cookies) > 0 {
		parts := make([]string, 0, len(e.Cookies))
		for k, v := range e.Cookies {
			if k != "" && v != "" {
				parts = append(parts, k+"="+v)
			}
		}
		if len(parts) > 0 {
			h.Set("Cookie", strings.Join(parts, "; "))
		}
	}
	return h
}

// Scrape fetches TikTok comments (and optionally threaded replies) using cursor pagination.
func (e *TikTokAPIEngine) Scrape(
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

	baseURL := strings.TrimRight(e.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultTikTokAPIBaseURL
	}

	dedup := parser.NewDeduplicator()
	var (
		mu             sync.Mutex
		warnings       []string
		totalReported  *int
		cursor         = "0"
		stopReason     = "completed"
		fetchedParents = make(map[string]bool)
	)

	headers := e.buildHeaders(target.CanonicalURL)

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if cfg.Limit > 0 && dedup.Len() >= cfg.Limit {
			stopReason = "limit_reached"
			break
		}

		params := url.Values{}
		params.Set("aid", "1988")
		params.Set("aweme_id", target.MediaID)
		params.Set("count", "20")
		params.Set("cursor", cursor)

		endpoint := fmt.Sprintf("%s/list/?%s", baseURL, params.Encode())
		payload, err := e.requestJSON(ctx, client, endpoint, headers, cfg)
		if err != nil {
			return nil, err
		}

		page := parseTikTokCommentsPayload(payload, target.ID, target.CanonicalURL, "", cfg.IncludeReplies)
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

		// Interleave reply fetching per page so cfg.Limit does not starve replies on high-comment videos.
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
						replyCursor := "0"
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
							rparams.Set("aid", "1988")
							rparams.Set("item_id", target.MediaID)
							rparams.Set("comment_id", parent.ID)
							rparams.Set("count", "20")
							rparams.Set("cursor", replyCursor)

							replyEndpoint := fmt.Sprintf("%s/list/reply/?%s", baseURL, rparams.Encode())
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

							rPage := parseTikTokCommentsPayload(rPayload, target.ID, target.CanonicalURL, parent.ID, false)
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

							if !rPage.HasNextPage || rPage.NextCursor == "" || rPage.NextCursor == replyCursor || rAdded == 0 {
								return nil
							}
							replyCursor = rPage.NextCursor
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
		if !page.HasNextPage || page.NextCursor == "" || page.NextCursor == cursor || added == 0 {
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

	postMeta := &models.PostMetadata{
		Shortcode:    target.ID,
		MediaID:      target.MediaID,
		OriginalURL:  target.OriginalURL,
		AuthorHandle: extractTikTokAuthorHandle(target.CanonicalURL),
		Format:       target.Format,
		CollectedAt:  time.Now().UTC().Format(time.RFC3339),
		Source:       "api",
		FieldProvenance: map[string]string{
			"platform": "observed",
		},
	}

	return &models.ScrapeResult{
		Platform:           string(models.PlatformTikTok),
		PostURL:            target.CanonicalURL,
		OriginalURL:        target.OriginalURL,
		Shortcode:          target.ID,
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

func (e *TikTokAPIEngine) requestJSON(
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
			return nil, &ScraperError{Msg: "build TikTok request", Err: err}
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
			return nil, &ScraperError{Msg: "network error requesting TikTok API", Err: err}
		}

		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		resp.Body.Close()

		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, &AuthenticationError{
				Msg: fmt.Sprintf("TikTok API returned HTTP %d. Try `--engine browser` or provide a TikTok session cookie.", resp.StatusCode),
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
				Msg: "TikTok rate-limited requests (HTTP 429). Wait a few minutes or increase --delay-min / --delay-max.",
			}
		}
		if resp.StatusCode >= 500 {
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &ScraperError{Msg: fmt.Sprintf("TikTok server error (HTTP %d)", resp.StatusCode)}
		}
		if resp.StatusCode != http.StatusOK {
			snippet := string(bodyBytes)
			if len(snippet) > 200 {
				snippet = snippet[:200]
			}
			return nil, &ScraperError{Msg: fmt.Sprintf("unexpected HTTP %d from TikTok API: %s", resp.StatusCode, snippet)}
		}
		if readErr != nil {
			return nil, &ScraperError{Msg: "read TikTok response body", Err: readErr}
		}
		if len(strings.TrimSpace(string(bodyBytes))) == 0 {
			return nil, &ScraperError{Msg: "TikTok returned an empty response body (possible anti-bot gate); try `--engine browser`"}
		}

		var data map[string]any
		if err := json.Unmarshal(bodyBytes, &data); err != nil {
			return nil, &ScraperError{Msg: "TikTok returned non-JSON response (possible challenge or login wall); try `--engine browser`", Err: err}
		}

		if sc, exists := data["status_code"]; exists {
			if code, err := strconv.Atoi(ttAsString(sc)); err == nil && code != 0 {
				msg := strings.TrimSpace(ttAsString(data["status_msg"]))
				if msg == "" {
					msg = fmt.Sprintf("status_code %d", code)
				}
				return nil, &ScraperError{Msg: fmt.Sprintf("TikTok API error: %s", msg)}
			}
		}

		return data, nil
	}

	return nil, &ScraperError{Msg: fmt.Sprintf("TikTok request failed after %d retries", maxRetries), Err: lastErr}
}

// TikTokBrowserEngine scrapes TikTok comments by intercepting web JSON responses
// inside a real Chromium browser via CDP.
type TikTokBrowserEngine struct {
	Cookies map[string]string
}

// Scrape opens the TikTok video URL in system Chrome/Chromium, intercepts comment
// API JSON payloads, and scrolls/expands replies up to cfg.Limit.
func (e *TikTokBrowserEngine) Scrape(
	ctx context.Context,
	target Target,
	cfg models.ScrapeConfig,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	browserPath := FindSystemBrowser()
	if browserPath == "" {
		return nil, &ScraperError{
			Msg: "No Chromium-based browser found for TikTok browser engine (checked Chrome, Brave, Edge, Arc, Chromium).",
		}
	}

	startTime := time.Now()
	opts := browser.ExecAllocatorOptions(browser.Options{
		ExecPath:     browserPath,
		UserAgent:    session.DefaultUserAgent,
		Proxy:        cfg.Proxy,
		Headed:       cfg.Headed,
		WindowWidth:  1280,
		WindowHeight: 900,
	})

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelAlloc()

	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx)
	defer cancelBrowser()

	dedup := parser.NewDeduplicator()
	var (
		mu            sync.Mutex
		pendingReqs   = make(map[network.RequestID]string)
		totalReported *int
		warnings      []string
		postMeta      *models.PostMetadata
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
			if !(strings.Contains(u, "/api/comment/list/") || strings.Contains(u, "/api/comment/list/reply/")) {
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
			reqURL, tracked := pendingReqs[msg.RequestID]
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

				var payload map[string]any
				if err := json.Unmarshal([]byte(bodyRes.Body), &payload); err != nil {
					return
				}

				parentID := ""
				if parsedURL, perr := url.Parse(reqURL); perr == nil {
					parentID = strings.TrimSpace(parsedURL.Query().Get("comment_id"))
				}

				parsed := parseTikTokCommentsPayload(payload, target.ID, target.CanonicalURL, parentID, cfg.IncludeReplies)
				mu.Lock()
				if parsed.TotalCount != nil && totalReported == nil {
					v := *parsed.TotalCount
					totalReported = &v
				}
				added := 0
				for _, c := range parsed.Comments {
					if !cfg.IncludeReplies && c.IsReply {
						continue
					}
					if dedup.Add(c) {
						added++
					}
				}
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

	if len(e.Cookies) > 0 {
		expiry := cdp.TimeSinceEpoch(time.Now().Add(30 * 24 * time.Hour).Unix())
		for name, val := range e.Cookies {
			if name == "" || val == "" {
				continue
			}
			_, _ = chromedp.Call(browserCtx, network.SetCookie, network.SetCookieParams{
				Name:    name,
				Value:   val,
				Domain:  ".tiktok.com",
				Path:    "/",
				Expires: expiry,
			})
		}
	}

	if err := chromedp.Do(browserCtx, chromedp.Navigate(target.CanonicalURL)); err != nil {
		return nil, &ScraperError{Msg: "navigate to TikTok video", Err: err}
	}

	if err := sleepContext(ctx, 2500*time.Millisecond); err != nil {
		return nil, err
	}

	// Best-effort extraction of video/creator metadata from page rehydration JSON.
	if val, err := chromedp.Run(browserCtx, chromedp.Evaluate[string](`(() => {
		const el = document.querySelector('script#__UNIVERSAL_DATA_FOR_REHYDRATION__');
		return el ? (el.textContent || '') : '';
	})()`)); err == nil && strings.TrimSpace(val) != "" {
		var rehydration map[string]any
		if json.Unmarshal([]byte(val), &rehydration) == nil {
			postMeta = extractTikTokPostMetadata(rehydration, target.ID, target.OriginalURL, "browser")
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

		_, _ = chromedp.Run(browserCtx, chromedp.Evaluate[chromedp.Void](tiktokBrowserInteractionJS(cfg.IncludeReplies)))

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
	mu.Unlock()

	stopReason := "completed"
	if cfg.Limit > 0 && len(comments) >= cfg.Limit {
		stopReason = "limit_reached"
	}
	if len(comments) == 0 {
		warnCopy = append(warnCopy, "No TikTok comments were intercepted in browser mode. TikTok may require login or manual verification.")
		stopReason = "partial"
	}

	if postMeta == nil {
		postMeta = &models.PostMetadata{
			Shortcode:    target.ID,
			MediaID:      target.MediaID,
			OriginalURL:  target.OriginalURL,
			AuthorHandle: extractTikTokAuthorHandle(target.CanonicalURL),
			Format:       target.Format,
			CollectedAt:  time.Now().UTC().Format(time.RFC3339),
			Source:       "browser",
			FieldProvenance: map[string]string{
				"platform": "observed",
			},
		}
	}

	return &models.ScrapeResult{
		Platform:           string(models.PlatformTikTok),
		PostURL:            target.CanonicalURL,
		OriginalURL:        target.OriginalURL,
		Shortcode:          target.ID,
		MediaID:            target.MediaID,
		EngineUsed:         "browser",
		RequestLimit:       cfg.Limit,
		IncludeReplies:     cfg.IncludeReplies,
		StopReason:         stopReason,
		Comments:           comments,
		TotalReportedCount: tr,
		ElapsedSeconds:     time.Since(startTime).Seconds(),
		Warnings:           warnCopy,
		PostMetadata:       postMeta,
	}, nil
}

func tiktokBrowserInteractionJS(includeReplies bool) string {
	repliesFlag := "false"
	if includeReplies {
		repliesFlag = "true"
	}
	return fmt.Sprintf(`(() => {
		const clickByText = (texts) => {
			const btns = Array.from(document.querySelectorAll('button, [role="button"], span, p'));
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
		// Dismiss common cookie/guest banners
		clickByText(['decline optional cookies', 'continue as guest', 'not now']);
		// Switch to Comments tab if present
		const commentTab = document.querySelector('[data-e2e="comment-icon"], [data-e2e="comment-tab"]');
		if (commentTab && commentTab.getAttribute('aria-selected') === 'false') {
			commentTab.click();
		}
		if (%s) {
			const replyRe = /^(view|see)\s+(all\s+)?(\d+\s+)?(more\s+)?repl(y|ies)/i;
			const moreRe = /^view\s+\d+\s+more/i;
			let clicked = 0;
			const candidates = Array.from(document.querySelectorAll('button, [role="button"], span, p'));
			for (const el of candidates) {
				if (clicked >= 3) break;
				if (el.dataset && el.dataset.discoursaClicked) continue;
				const t = (el.textContent || '').trim();
				if (t.length === 0 || t.length > 60) continue;
				if (replyRe.test(t) || moreRe.test(t)) {
					if (el.dataset) el.dataset.discoursaClicked = '1';
					el.click();
					clicked++;
				}
			}
		}
		// Scroll comment container + window
		const containers = Array.from(document.querySelectorAll('[class*="CommentList"], [data-e2e="comment-list"], div'));
		for (const el of containers) {
			if (el.scrollHeight > el.clientHeight + 80 && el.clientHeight > 200) {
				el.scrollTop = el.scrollHeight;
			}
		}
		window.scrollBy(0, 900);
	})()`, repliesFlag)
}
