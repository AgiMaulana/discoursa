package xsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/AgiMaulana/discoursa/internal/browser"
	"github.com/AgiMaulana/discoursa/internal/session"
)

// DefaultWebBearerToken is X's public web client bearer token used by the browser SPA.
const DefaultWebBearerToken = "AAAAAAAAAAAAAAAAAAAAANRILgAAAAAAnNwIzUejRCOuH5E6I8xnZz4puTs%3D1Zv7ttfk8LF81IUq16cHjhLTvJu4FA33AGWWjCpTnA"

var (
	verifySettingsURL    = "https://x.com/i/api/1.1/account/settings.json"
	verifyCredentialsURL = "https://api.x.com/1.1/account/verify_credentials.json?skip_status=true&include_entities=false"
)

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

// HasBrowserProfile reports whether a persistent X login browser profile exists on disk.
func HasBrowserProfile() bool {
	return HasBrowserProfileAt(DefaultBrowserProfileDir())
}

// HasBrowserProfileAt reports whether the given X browser profile directory exists and is non-empty.
func HasBrowserProfileAt(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

// ResetBrowserProfile deletes the persistent X login browser profile directory.
func ResetBrowserProfile() error {
	return ResetBrowserProfileAt(DefaultBrowserProfileDir())
}

// ResetBrowserProfileAt deletes the specified X browser profile directory.
func ResetBrowserProfileAt(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("reset X browser profile: %w", err)
	}
	return nil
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

// SaveSessionMetadata persists verified X account metadata (username and optional user ID)
// into an existing saved X session file without disturbing stored cookies.
func SaveSessionMetadata(path, username, userID string) error {
	username = strings.TrimSpace(strings.TrimPrefix(username, "@"))
	userID = strings.TrimSpace(userID)
	if path == "" || (username == "" && userID == "") {
		return nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read X session file: %w", err)
	}

	var state storageState
	if err := json.Unmarshal(data, &state); err == nil && len(state.Cookies) > 0 {
		return nil
	}

	var flat map[string]any
	if err := json.Unmarshal(data, &flat); err != nil {
		return fmt.Errorf("parse X session file: %w", err)
	}
	if flat == nil {
		flat = make(map[string]any)
	}

	meta, _ := flat["_meta"].(map[string]any)
	if meta == nil {
		meta = make(map[string]any)
	}
	if username != "" {
		meta["username"] = username
	}
	if userID != "" {
		meta["user_id"] = userID
	}
	flat["_meta"] = meta

	encoded, err := json.MarshalIndent(flat, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal X session metadata: %w", err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return fmt.Errorf("write X session file: %w", err)
	}
	return nil
}

// VerifySession checks whether the X session (auth_token + ct0) is currently accepted by X.
func VerifySession(ctx context.Context, info session.Info, client *http.Client) session.VerificationResult {
	if !IsAuthenticated(info) {
		return session.VerificationResult{
			Valid:   false,
			Message: "Both auth_token and ct0 cookies are required for X.",
		}
	}
	if client == nil {
		client = &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	if res, handled := verifyViaSettings(ctx, info, client); handled {
		return res
	}
	return verifyViaCredentials(ctx, info, client)
}

func verifyViaSettings(ctx context.Context, info session.Info, client *http.Client) (session.VerificationResult, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, verifySettingsURL, nil)
	if err != nil {
		return session.VerificationResult{Valid: false, Message: err.Error()}, true
	}
	req.Header = BuildAPIHeaders(info, "https://x.com/home")

	resp, err := client.Do(req)
	if err != nil {
		return session.VerificationResult{Valid: false, Message: fmt.Sprintf("Network error: %v", err)}, true
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return session.VerificationResult{
			Valid:   false,
			Message: fmt.Sprintf("X session rejected (HTTP %d). Re-import or sign in again.", resp.StatusCode),
		}, true
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := strings.ToLower(resp.Header.Get("Location"))
		if strings.Contains(loc, "/login") || strings.Contains(loc, "/i/flow/login") {
			return session.VerificationResult{Valid: false, Message: "X session expired (redirected to login)."}, true
		}
		return session.VerificationResult{}, false
	}
	if resp.StatusCode != http.StatusOK {
		return session.VerificationResult{}, false
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return session.VerificationResult{}, false
	}

	var payload struct {
		ScreenName string `json:"screen_name"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return session.VerificationResult{}, false
	}
	screenName := strings.TrimSpace(payload.ScreenName)
	if screenName == "" {
		return session.VerificationResult{}, false
	}
	return session.VerificationResult{
		Valid:    true,
		Username: screenName,
		Message:  "X session is active.",
	}, true
}

func verifyViaCredentials(ctx context.Context, info session.Info, client *http.Client) session.VerificationResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, verifyCredentialsURL, nil)
	if err != nil {
		return session.VerificationResult{Valid: false, Message: err.Error()}
	}
	req.Header = BuildAPIHeaders(info, "https://x.com/home")

	resp, err := client.Do(req)
	if err != nil {
		return session.VerificationResult{Valid: false, Message: fmt.Sprintf("Network error: %v", err)}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return session.VerificationResult{
			Valid:   false,
			Message: fmt.Sprintf("X session rejected (HTTP %d). Re-import or sign in again.", resp.StatusCode),
		}
	}
	if resp.StatusCode != http.StatusOK {
		return session.VerificationResult{
			Valid:   false,
			Message: fmt.Sprintf("Unexpected HTTP %d from X while verifying session.", resp.StatusCode),
		}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return session.VerificationResult{Valid: false, Message: fmt.Sprintf("Failed to read X response: %v", err)}
	}

	var payload struct {
		ScreenName string `json:"screen_name"`
		IDStr      string `json:"id_str"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return session.VerificationResult{Valid: false, Message: "X returned non-JSON response (session may be expired)."}
	}
	if strings.TrimSpace(payload.ScreenName) == "" {
		return session.VerificationResult{Valid: false, Message: "X session is invalid or logged out."}
	}
	return session.VerificationResult{
		Valid:    true,
		Username: strings.TrimSpace(payload.ScreenName),
		UserID:   strings.TrimSpace(payload.IDStr),
		Message:  "X session is active.",
	}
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
	return InteractiveLoginAt(ctx, browserPath, DefaultBrowserProfileDir(), sessionPath, timeout)
}

// InteractiveLoginAt opens the user's installed Chromium browser to X's login flow
// using the given persistent profile directory, waits for auth_token and ct0 cookies,
// and persists them to sessionPath.
func InteractiveLoginAt(ctx context.Context, browserPath, profileDir, sessionPath string, timeout time.Duration) (session.Info, error) {
	if browserPath == "" {
		return session.Info{}, errors.New("no Chromium-based browser found (Chrome, Edge, Brave, Arc, or Chromium)")
	}
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	if strings.TrimSpace(profileDir) == "" {
		profileDir = DefaultBrowserProfileDir()
	}

	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return session.Info{}, fmt.Errorf("create persistent X browser profile directory: %w", err)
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
