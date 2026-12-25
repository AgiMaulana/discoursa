package xsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/AgiMaulana/discoursa/internal/session"
)

// DefaultWebBearerToken is X's public web client bearer token used by the browser SPA.
const DefaultWebBearerToken = "AAAAAAAAAAAAAAAAAAAAANRILgAAAAAAnNwIzUejRCOuH5E6I8xnZz4puTs%3D1Zv7ttfk8LF81IUq16cHjhLTvJu4FA33AGWWjCpTnA"

// DefaultSessionPath returns the OS-standard config path for the X session file.
func DefaultSessionPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return "x_session.json"
	}
	return filepath.Join(configDir, "ig-scraper", "x_session.json")
}

// DefaultBrowserProfileDir returns the persistent Chromium profile directory for X logins.
func DefaultBrowserProfileDir() string {
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return "x-browser-profile"
	}
	return filepath.Join(configDir, "ig-scraper", "x-browser-profile")
}

// IsAuthenticated reports whether both auth_token and ct0 cookies are present.
func IsAuthenticated(info session.Info) bool {
	return strings.TrimSpace(info.Cookies["auth_token"]) != "" &&
		strings.TrimSpace(info.Cookies["ct0"]) != ""
}

// LoadSession resolves X authentication cookies using the precedence:
// 1. Explicit sessionPath (when non-empty)
// 2. Environment variables X_AUTH_TOKEN + X_CT0 (optional X_BEARER_TOKEN)
// 3. Default OS config x_session.json (falling back to ./x_session.json)
func LoadSession(explicitPath string) session.Info {
	if explicitPath != "" {
		if info, ok := loadFromFile(explicitPath); ok {
			return info
		}
	}

	authToken := strings.TrimSpace(os.Getenv("X_AUTH_TOKEN"))
	ct0 := strings.TrimSpace(os.Getenv("X_CT0"))
	if authToken != "" && ct0 != "" {
		cookies := map[string]string{
			"auth_token": authToken,
			"ct0":        ct0,
		}
		if bearer := strings.TrimSpace(os.Getenv("X_BEARER_TOKEN")); bearer != "" {
			cookies["bearer_token"] = bearer
		}
		return session.Info{
			Cookies: cookies,
			Source:  "env:X_AUTH_TOKEN",
		}
	}

	if explicitPath == "" {
		if info, ok := loadFromFile(DefaultSessionPath()); ok {
			return info
		}
		if info, ok := loadFromFile("x_session.json"); ok {
			return info
		}
	}

	return session.Info{
		Cookies: map[string]string{},
		Source:  "none",
	}
}

type storageState struct {
	Cookies []struct {
		Name   string `json:"name"`
		Value  string `json:"value"`
		Domain string `json:"domain"`
	} `json:"cookies"`
}

func loadFromFile(path string) (session.Info, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return session.Info{}, false
	}
	cookies := make(map[string]string)
	var username string

	var state storageState
	if err := json.Unmarshal(data, &state); err == nil && len(state.Cookies) > 0 {
		for _, c := range state.Cookies {
			if c.Name == "" {
				continue
			}
			d := strings.ToLower(c.Domain)
			if d == "" || strings.Contains(d, "x.com") || strings.Contains(d, "twitter.com") {
				cookies[c.Name] = c.Value
			}
		}
	} else {
		var flat map[string]any
		if err := json.Unmarshal(data, &flat); err != nil {
			return session.Info{}, false
		}
		for k, v := range flat {
			if str, ok := v.(string); ok {
				cookies[k] = str
				continue
			}
			if k == "_meta" {
				if meta, ok := v.(map[string]any); ok {
					if u, ok := meta["username"].(string); ok {
						username = strings.TrimSpace(u)
					}
				}
			}
		}
	}

	return session.Info{
		Cookies:  cookies,
		Username: username,
		Source:   "file:" + path,
		Path:     path,
	}, true
}

// SaveSession persists X cookies to path (or DefaultSessionPath() if empty) with 0600 permissions.
func SaveSession(path string, cookies map[string]string) (session.Info, error) {
	if strings.TrimSpace(cookies["auth_token"]) == "" || strings.TrimSpace(cookies["ct0"]) == "" {
		return session.Info{}, errors.New("both auth_token and ct0 cookies are required for X")
	}
	if path == "" {
		path = DefaultSessionPath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return session.Info{}, fmt.Errorf("create X session directory: %w", err)
	}
	clean := make(map[string]string, len(cookies))
	for k, v := range cookies {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			clean[k] = v
		}
	}
	encoded, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return session.Info{}, fmt.Errorf("marshal X session: %w", err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return session.Info{}, fmt.Errorf("write X session file: %w", err)
	}
	return session.Info{
		Cookies: clean,
		Source:  "file:" + path,
		Path:    path,
	}, nil
}

// ClearSession removes the saved X session file.
func ClearSession(path string) error {
	if path == "" {
		path = DefaultSessionPath()
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove X session file: %w", err)
	}
	return nil
}

// BuildAPIHeaders builds HTTP headers expected by X's web GraphQL endpoints.
func BuildAPIHeaders(info session.Info, referer string) http.Header {
	if referer == "" {
		referer = "https://x.com/"
	}
	bearer := strings.TrimSpace(info.Cookies["bearer_token"])
	if bearer == "" {
		bearer = DefaultWebBearerToken
	}

	h := make(http.Header)
	h.Set("User-Agent", session.DefaultUserAgent)
	h.Set("Accept", "*/*")
	h.Set("Accept-Language", "en-US,en;q=0.9")
	h.Set("Authorization", "Bearer "+bearer)
	h.Set("Referer", referer)
	h.Set("X-Twitter-Active-User", "yes")
	h.Set("X-Twitter-Auth-Type", "OAuth2Session")
	h.Set("X-Twitter-Client-Language", "en")
	if ct0 := strings.TrimSpace(info.Cookies["ct0"]); ct0 != "" {
		h.Set("X-Csrf-Token", ct0)
	}

	// Exclude internal bearer_token pseudo-cookie from Cookie header.
	var parts []string
	for k, v := range info.Cookies {
		if k == "" || v == "" || k == "bearer_token" {
			continue
		}
		parts = append(parts, k+"="+v)
	}
	if len(parts) > 0 {
		h.Set("Cookie", strings.Join(parts, "; "))
	}
	return h
}

// InteractiveLogin opens the user's installed Chromium browser to X's login flow,
// waits for auth_token and ct0 cookies, and persists them to sessionPath.
func InteractiveLogin(ctx context.Context, browserPath, sessionPath string, timeout time.Duration) (session.Info, error) {
	if browserPath == "" {
		return session.Info{}, errors.New("no Chromium-based browser found (Chrome, Edge, Brave, Arc, or Chromium)")
	}
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}

	profileDir := DefaultBrowserProfileDir()
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return session.Info{}, fmt.Errorf("create persistent X browser profile directory: %w", err)
	}

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(browserPath),
		chromedp.UserDataDir(profileDir),
		chromedp.Flag("headless", false),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.UserAgent(session.DefaultUserAgent),
		chromedp.WindowSize(1280, 850),
	)

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelAlloc()

	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx)
	defer cancelBrowser()

	timeoutCtx, cancelTimeout := context.WithTimeout(browserCtx, timeout)
	defer cancelTimeout()

	if _, err := chromedp.Call(timeoutCtx, network.Enable, network.EnableParams{}); err != nil {
		return session.Info{}, fmt.Errorf("enable CDP network tracking: %w", err)
	}
	if err := chromedp.Do(timeoutCtx, chromedp.Navigate("https://x.com/i/flow/login")); err != nil {
		return session.Info{}, fmt.Errorf("open X login page: %w", err)
	}

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-timeoutCtx.Done():
			if ctx.Err() != nil {
				return session.Info{}, ctx.Err()
			}
			return session.Info{}, fmt.Errorf("X login timed out after %s without receiving auth_token and ct0", timeout)
		case <-ticker.C:
			res, err := chromedp.Call(timeoutCtx, network.GetCookies, network.GetCookiesParams{
				URLs: []string{"https://x.com", "https://twitter.com"},
			})
			if err != nil {
				if timeoutCtx.Err() != nil {
					continue
				}
				return session.Info{}, fmt.Errorf("browser closed before X login completed: %w", err)
			}
			cookies := make(map[string]string, len(res.Cookies))
			for _, ck := range res.Cookies {
				if ck.Name != "" && ck.Value != "" {
					cookies[ck.Name] = ck.Value
				}
			}
			if cookies["auth_token"] != "" && cookies["ct0"] != "" {
				return SaveSession(sessionPath, cookies)
			}
		}
	}
}
