package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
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
	"github.com/AgiMaulana/discoursa/internal/shortcode"
)

// FindSystemBrowser locates an installed Chromium-based browser on the user's machine.
// This avoids bundling a 250 MB Chromium binary or Node.js driver.
func FindSystemBrowser() string {
	var candidates []string

	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Arc.app/Contents/MacOS/Arc",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	case "windows":
		localAppData := os.Getenv("LOCALAPPDATA")
		programFiles := os.Getenv("PROGRAMFILES")
		programFilesX86 := os.Getenv("PROGRAMFILES(X86)")
		candidates = []string{
			programFiles + `\Google\Chrome\Application\chrome.exe`,
			programFilesX86 + `\Google\Chrome\Application\chrome.exe`,
			localAppData + `\Google\Chrome\Application\chrome.exe`,
			programFiles + `\Microsoft\Edge\Application\msedge.exe`,
			programFilesX86 + `\Microsoft\Edge\Application\msedge.exe`,
			programFiles + `\BraveSoftware\Brave-Browser\Application\brave.exe`,
			localAppData + `\BraveSoftware\Brave-Browser\Application\brave.exe`,
		}
	default:
		for _, bin := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "brave-browser", "microsoft-edge"} {
			if p, err := exec.LookPath(bin); err == nil {
				return p
			}
		}
	}

	for _, p := range candidates {
		if p != "" {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}

	return ""
}

// DefaultBrowserProfileDir returns the persistent Chromium profile directory
// used by InteractiveLogin so users do not need to re-authenticate every time.
func DefaultBrowserProfileDir() string {
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return "browser-profile"
	}
	return filepath.Join(configDir, "ig-scraper", "browser-profile")
}

// HasBrowserProfile reports whether a persistent login browser profile exists on disk.
func HasBrowserProfile() bool {
	return HasBrowserProfileAt(DefaultBrowserProfileDir())
}

// HasBrowserProfileAt reports whether the given browser profile directory exists and is non-empty.
func HasBrowserProfileAt(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

// ResetBrowserProfile deletes the persistent login browser profile directory.
func ResetBrowserProfile() error {
	return ResetBrowserProfileAt(DefaultBrowserProfileDir())
}

// ResetBrowserProfileAt deletes the specified browser profile directory.
func ResetBrowserProfileAt(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("reset browser profile: %w", err)
	}
	return nil
}

// InteractiveLogin opens the user's installed Chromium-based browser to Instagram's
// login page using a persistent app-managed profile, captures the sessionid + csrftoken
// cookies via CDP once a valid session is active, and persists them to sessionPath.
//
// Because the profile persists across runs, users who already logged in during a
// previous session are re-authenticated automatically without typing credentials again.
// If an older cached sessionid in the profile is rejected by Instagram, the browser
// stays open on the login page until a new valid sessionid is established.
func InteractiveLogin(ctx context.Context, sessionPath string, timeout time.Duration) (session.Info, error) {
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	browserPath := FindSystemBrowser()
	if browserPath == "" {
		return session.Info{}, &ScraperError{
			Msg: "No Chromium-based browser found (Chrome, Edge, Brave, Arc, or Chromium). " +
				"Install one of them or use `discoursa login --manual` / IG_SESSION_ID.",
		}
	}

	profileDir := DefaultBrowserProfileDir()
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return session.Info{}, &ScraperError{Msg: "create persistent browser profile directory", Err: err}
	}

	opts := browser.ExecAllocatorOptions(browser.Options{
		ExecPath:     browserPath,
		UserDataDir:  profileDir,
		UserAgent:    session.DefaultUserAgent,
		Headed:       true,
		WindowWidth:  1280,
		WindowHeight: 850,
	})

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelAlloc()

	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx)
	defer cancelBrowser()

	timeoutCtx, cancelTimeout := context.WithTimeout(browserCtx, timeout)
	defer cancelTimeout()

	if _, err := chromedp.Call(timeoutCtx, network.Enable, network.EnableParams{}); err != nil {
		return session.Info{}, &ScraperError{Msg: "enable CDP network tracking", Err: err}
	}
	if err := chromedp.Do(timeoutCtx, chromedp.Navigate("https://www.instagram.com/accounts/login/")); err != nil {
		return session.Info{}, &ScraperError{Msg: "open Instagram login page", Err: err}
	}

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	rejectedSessions := make(map[string]bool)

	for {
		select {
		case <-timeoutCtx.Done():
			if ctx.Err() != nil {
				return session.Info{}, ctx.Err()
			}
			return session.Info{}, &AuthenticationError{
				Msg: fmt.Sprintf("Login timed out after %s without receiving an Instagram session.", timeout),
			}
		case <-ticker.C:
			res, err := chromedp.Call(timeoutCtx, network.GetCookies, network.GetCookiesParams{
				URLs: []string{"https://www.instagram.com"},
			})
			if err != nil {
				if timeoutCtx.Err() != nil {
					continue
				}
				return session.Info{}, &ScraperError{Msg: "browser closed before login completed", Err: err}
			}

			cookieMap := make(map[string]string, len(res.Cookies))
			for _, ck := range res.Cookies {
				if ck.Name != "" && ck.Value != "" {
					cookieMap[ck.Name] = ck.Value
				}
			}
			sid := cookieMap["sessionid"]
			if sid == "" || rejectedSessions[sid] {
				continue
			}

			ver := session.Verify(timeoutCtx, session.Info{Cookies: cookieMap}, nil)
			if ver.Valid {
				return session.Save(sessionPath, cookieMap)
			}
			if strings.HasPrefix(ver.Message, "Network error:") {
				// Transient network hiccup; retry on the next tick.
				continue
			}
			// Stale or refused sessionid from a previous persistent browser session:
			// keep the browser open so the user can sign in cleanly.
			rejectedSessions[sid] = true
		}
	}
}

var igChildCommentsParentRe = regexp.MustCompile(`/comments/([^/?]+)/child_comments/?`)

// BrowserEngine intercepts Instagram GraphQL & REST JSON responses using system Chrome via CDP.
type BrowserEngine struct {
	Session session.Info
}

// NewBrowserEngine creates a BrowserEngine backed by system Chrome/Edge CDP.
func NewBrowserEngine(sess session.Info) *BrowserEngine {
	return &BrowserEngine{Session: sess}
}

// Scrape opens the Instagram post in Chrome via CDP and intercepts comment JSON responses.
func (e *BrowserEngine) Scrape(
	ctx context.Context,
	target shortcode.Target,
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
	tmpProfile, err := os.MkdirTemp("", "ig-scraper-browser-*")
	if err != nil {
		return nil, &ScraperError{Msg: "create temporary browser profile", Err: err}
	}
	defer os.RemoveAll(tmpProfile)

	opts := browser.ExecAllocatorOptions(browser.Options{
		ExecPath:     browserPath,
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
			if !(strings.Contains(u, "graphql/query") || strings.Contains(u, "/api/graphql") || strings.Contains(u, "/api/v1/media/")) {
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

				rawText := strings.TrimPrefix(string(bodyRes.Body), "for (;;);")
				var payload any
				if err := json.Unmarshal([]byte(rawText), &payload); err != nil {
					return
				}

				urlParentID := ""
				if m := igChildCommentsParentRe.FindStringSubmatch(reqURL); len(m) == 2 {
					urlParentID = m[1]
				}
				parsed := parser.ExtractCommentsFromPayloadWithParent(payload, target.Shortcode, target.CanonicalURL, urlParentID, cfg.IncludeReplies)
				pm := parser.ExtractPostMetadataFromPayload(payload, target.Shortcode, target.MediaID, "browser")
				mu.Lock()
				if pm != nil {
					postMeta = parser.MergePostMetadata(postMeta, pm)
				}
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

	// Inject session cookies if available
	if e.Session.IsAuthenticated() {
		expiry := cdp.TimeSinceEpoch(time.Now().Add(30 * 24 * time.Hour).Unix())
		for name, val := range e.Session.Cookies {
			if name == "" || val == "" {
				continue
			}
			_, _ = chromedp.Call(browserCtx, network.SetCookie, network.SetCookieParams{
				Name:    name,
				Value:   val,
				Domain:  ".instagram.com",
				Path:    "/",
				Expires: expiry,
			})
		}
	}

	if err := chromedp.Do(browserCtx, chromedp.Navigate(target.CanonicalURL)); err != nil {
		return nil, &ScraperError{Msg: "navigate to Instagram post", Err: err}
	}

	// Wait briefly for initial hydration & comment responses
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

		// Dismiss popups, click load-more / view-replies, and scroll comment containers
		_, _ = chromedp.Run(browserCtx, chromedp.Evaluate[chromedp.Void](browserInteractionJS(cfg.IncludeReplies)))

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
		warnCopy = append(warnCopy, "No comments were intercepted in browser mode. Instagram may require login (`discoursa login`).")
		stopReason = "partial"
	}
	if pmCopy != nil {
		if pmCopy.OriginalURL == "" {
			pmCopy.OriginalURL = target.OriginalURL
		}
		if (pmCopy.Format == "" || pmCopy.Format == "unknown") && target.Format != "" && target.Format != "unknown" {
			pmCopy.Format = target.Format
		}
	}

	return &models.ScrapeResult{
		PostURL:            target.CanonicalURL,
		OriginalURL:        target.OriginalURL,
		Shortcode:          target.Shortcode,
		MediaID:            target.MediaID,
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

func browserInteractionJS(includeReplies bool) string {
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
		// Dismiss common popups
		clickByText(['not now', 'decline optional cookies']);
		// Click load more comments
		const loadMore = document.querySelector('button[aria-label*="Load more comments" i], svg[aria-label*="Load more comments" i]');
		if (loadMore) {
			loadMore.click();
		} else {
			clickByText(['load more comments', 'view more comments']);
		}
		if (%s) {
			const replyRe = /^(view|see|show)\s+(all\s+)?(\d+\s+)?(more\s+)?repl(y|ies)/i;
			let clicked = 0;
			const candidates = Array.from(document.querySelectorAll('button, [role="button"], span'));
			for (const el of candidates) {
				if (clicked >= 3) break;
				if (el.dataset && el.dataset.discoursaClicked) continue;
				const t = (el.textContent || '').trim();
				if (t.length === 0 || t.length > 60) continue;
				if (replyRe.test(t)) {
					if (el.dataset) el.dataset.discoursaClicked = '1';
					el.click();
					clicked++;
				}
			}
		}
		// Scroll inner comment lists + window
		const lists = Array.from(document.querySelectorAll('ul, div[role="list"], section'));
		for (const el of lists) {
			if (el.scrollHeight > el.clientHeight + 50 && el.clientHeight > 150) {
				el.scrollTop = el.scrollHeight;
			}
		}
		window.scrollBy(0, 900);
	})()`, repliesFlag)
}
