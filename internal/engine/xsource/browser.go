package xsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/AgiMaulana/discoursa/internal/browser"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/parser"
	"github.com/AgiMaulana/discoursa/internal/session"
)

// BrowserEngine intercepts X GraphQL TweetDetail JSON responses using system Chrome via CDP.
type BrowserEngine struct {
	Session     session.Info
	BrowserPath string
}

// NewBrowserEngine creates a BrowserEngine backed by system Chrome/Edge CDP.
func NewBrowserEngine(sess session.Info, browserPath string) *BrowserEngine {
	return &BrowserEngine{
		Session:     sess,
		BrowserPath: browserPath,
	}
}

// Scrape opens the X post URL in Chrome via CDP and intercepts TweetDetail JSON responses.
func (e *BrowserEngine) Scrape(
	ctx context.Context,
	target Target,
	cfg models.ScrapeConfig,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	if e.BrowserPath == "" {
		return nil, errors.New("no Chromium-based browser found (Chrome, Edge, Brave, Arc, or Chromium) for X browser engine")
	}

	startTime := time.Now()
	tmpProfile, err := os.MkdirTemp("", "x-scraper-browser-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpProfile)

	opts := browser.ExecAllocatorOptions(browser.Options{
		ExecPath:     e.BrowserPath,
		UserDataDir:  tmpProfile,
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
		totalReported *int
		warnings      []string
		postMeta      *models.PostMetadata
		pendingReqs   = make(map[network.RequestID]string)
		newDataCh     = make(chan struct{}, 1)
		authRejected  bool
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
			if !strings.Contains(u, "TweetDetail") {
				return
			}
			if msg.Response.Status == 401 || msg.Response.Status == 403 {
				mu.Lock()
				authRejected = true
				mu.Unlock()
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

				var payload any
				if err := json.Unmarshal(bodyRes.Body, &payload); err != nil {
					return
				}

				page := ParseTweetDetailPayload(payload, target.TweetID, target.CanonicalURL, "browser")
				mu.Lock()
				if page.PostMetadata != nil && postMeta == nil {
					postMeta = page.PostMetadata
					postMeta.OriginalURL = target.OriginalURL
				}
				if page.TotalCount != nil && totalReported == nil {
					v := *page.TotalCount
					totalReported = &v
				}
				added := 0
				for _, c := range page.Comments {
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
		return nil, err
	}

	if IsAuthenticated(e.Session) {
		expiry := cdp.TimeSinceEpoch(time.Now().Add(30 * 24 * time.Hour).Unix())
		secure := true
		for name, val := range e.Session.Cookies {
			if name == "" || val == "" || name == "bearer_token" {
				continue
			}
			httpOnly := name == "auth_token"
			_, _ = chromedp.Call(browserCtx, network.SetCookie, network.SetCookieParams{
				Name:     name,
				Value:    val,
				Domain:   ".x.com",
				Path:     "/",
				Secure:   &secure,
				HTTPOnly: &httpOnly,
				Expires:  expiry,
			})
		}
	}

	if err := chromedp.Do(browserCtx, chromedp.Navigate(target.CanonicalURL)); err != nil {
		return nil, err
	}

	if err := sleepContext(ctx, 2500*time.Millisecond); err != nil {
		return nil, err
	}

	if currentURL, evalErr := chromedp.Run(browserCtx, chromedp.Evaluate[string]("window.location.href")); evalErr == nil && isXLoginWallURL(currentURL) {
		return nil, &AuthError{
			Msg: "X blocked reply access behind a login wall. Connect your X session in Account → X (Twitter) or run `discoursa login --platform x`.",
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

		_, _ = chromedp.Run(browserCtx, chromedp.Evaluate[chromedp.Void](xBrowserScrollJS(cfg.IncludeReplies)))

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
	wasAuthRejected := authRejected
	mu.Unlock()

	if len(comments) == 0 {
		if currentURL, evalErr := chromedp.Run(browserCtx, chromedp.Evaluate[string]("window.location.href")); evalErr == nil && isXLoginWallURL(currentURL) {
			return nil, &AuthError{
				Msg: "X blocked reply access behind a login wall. Connect your X session in Account → X (Twitter) or run `discoursa login --platform x`.",
			}
		}
		if wasAuthRejected {
			return nil, &AuthError{
				Msg: "X rejected the saved session cookies (HTTP 401/403). Re-import or sign in again in Account → X (Twitter).",
			}
		}
		if !IsAuthenticated(e.Session) {
			return nil, &AuthError{
				Msg: "X requires an authenticated session to load post replies. Connect your X session in Account → X (Twitter) or run `discoursa login --platform x`.",
			}
		}
	}

	stopReason := "completed"
	if cfg.Limit > 0 && len(comments) >= cfg.Limit {
		stopReason = "limit_reached"
	}
	if len(comments) == 0 {
		warnCopy = append(warnCopy, "No replies were intercepted from X in browser mode. The post may have no replies, or your X session may need re-authentication.")
		stopReason = "partial"
	}

	return &models.ScrapeResult{
		Platform:           "x",
		PostURL:            target.CanonicalURL,
		OriginalURL:        target.OriginalURL,
		Shortcode:          target.TweetID,
		MediaID:            target.TweetID,
		EngineUsed:         "browser",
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

func xBrowserScrollJS(includeReplies bool) string {
	repliesFlag := "false"
	if includeReplies {
		repliesFlag = "true"
	}
	return fmt.Sprintf(`(() => {
		const generalTargets = ['show probable spam', 'show additional replies', 'show more replies'];
		const replyTargets = ['show replies', 'more replies', 'show more replies', 'show additional replies'];
		const btns = Array.from(document.querySelectorAll('button, [role="button"], span'));
		let clicked = 0;
		for (const el of btns) {
			if (clicked >= 3) break;
			if (el.dataset && el.dataset.discoursaClicked) continue;
			const t = (el.textContent || '').trim().toLowerCase();
			if (t.length === 0 || t.length > 60) continue;
			const matchGeneral = generalTargets.some(lbl => t === lbl || t.includes(lbl));
			const matchReply = %s && replyTargets.some(lbl => t === lbl || t.includes(lbl));
			if (matchGeneral || matchReply) {
				if (el.dataset) el.dataset.discoursaClicked = '1';
				el.click();
				clicked++;
			}
		}
		window.scrollBy(0, 1200);
	})()`, repliesFlag)
}

func isXLoginWallURL(raw string) bool {
	u := strings.ToLower(strings.TrimSpace(raw))
	return strings.Contains(u, "/i/flow/login") || strings.Contains(u, "x.com/login") || strings.Contains(u, "twitter.com/login")
}
