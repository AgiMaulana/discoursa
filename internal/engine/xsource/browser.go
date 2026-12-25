package xsource

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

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

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(e.BrowserPath),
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
			if !strings.Contains(u, "TweetDetail") {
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
		for name, val := range e.Session.Cookies {
			if name == "" || val == "" || name == "bearer_token" {
				continue
			}
			_, _ = chromedp.Call(browserCtx, network.SetCookie, network.SetCookieParams{
				Name:    name,
				Value:   val,
				Domain:  ".x.com",
				Path:    "/",
				Expires: expiry,
			})
		}
	}

	if err := chromedp.Do(browserCtx, chromedp.Navigate(target.CanonicalURL)); err != nil {
		return nil, err
	}

	if err := sleepContext(ctx, 2500*time.Millisecond); err != nil {
		return nil, err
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

		_, _ = chromedp.Run(browserCtx, chromedp.Evaluate[chromedp.Void](browserScrollJS))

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
		warnCopy = append(warnCopy, "No replies were intercepted from X in browser mode. X may require login (`discoursa login --platform x`).")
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

const browserScrollJS = `(() => {
	const targets = ['show more replies', 'show probable spam', 'show replies', 'show more'];
	const btns = Array.from(document.querySelectorAll('button, [role="button"], span'));
	for (const el of btns) {
		const t = (el.textContent || '').trim().toLowerCase();
		if (targets.some(lbl => t === lbl || t.includes(lbl))) {
			el.click();
			break;
		}
	}
	window.scrollBy(0, 1200);
})()`
