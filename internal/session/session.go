package session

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
)

const (
	// InstagramWebAppID is Instagram's public Web App ID used by the browser SPA.
	InstagramWebAppID = "936619743392459"
	// DefaultUserAgent is a modern desktop Chrome UA string.
	DefaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// Info holds loaded Instagram authentication cookies and metadata.
type Info struct {
	Cookies  map[string]string `json:"cookies"`
	Username string            `json:"username,omitempty"`
	Source   string            `json:"source"`
	Path     string            `json:"path,omitempty"`
}

// VerificationResult summarizes a live session check against Instagram.
type VerificationResult struct {
	Valid    bool   `json:"valid"`
	Username string `json:"username,omitempty"`
	UserID   string `json:"user_id,omitempty"`
	Message  string `json:"message,omitempty"`
}

// IsAuthenticated reports whether a non-empty sessionid cookie is present.
func (s Info) IsAuthenticated() bool {
	return strings.TrimSpace(s.Cookies["sessionid"]) != ""
}

// CSRFToken returns the csrftoken cookie value, if present.
func (s Info) CSRFToken() string {
	return s.Cookies["csrftoken"]
}

// UserID returns the ds_user_id cookie value, if present.
func (s Info) UserID() string {
	return s.Cookies["ds_user_id"]
}

// CookieHeader formats all stored cookies as an HTTP Cookie header value.
func (s Info) CookieHeader() string {
	if len(s.Cookies) == 0 {
		return ""
	}
	parts := make([]string, 0, len(s.Cookies))
	for k, v := range s.Cookies {
		if k != "" && v != "" {
			parts = append(parts, k+"="+v)
		}
	}
	return strings.Join(parts, "; ")
}

// BuildAPIHeaders returns standard headers expected by Instagram's web JSON endpoints.
func (s Info) BuildAPIHeaders(referer string) http.Header {
	if referer == "" {
		referer = "https://www.instagram.com/"
	}
	h := make(http.Header)
	h.Set("User-Agent", DefaultUserAgent)
	h.Set("Accept", "*/*")
	h.Set("Accept-Language", "en-US,en;q=0.9")
	h.Set("Referer", referer)
	h.Set("X-IG-App-ID", InstagramWebAppID)
	h.Set("X-Requested-With", "XMLHttpRequest")
	h.Set("Sec-Fetch-Dest", "empty")
	h.Set("Sec-Fetch-Mode", "cors")
	h.Set("Sec-Fetch-Site", "same-origin")
	if csrf := s.CSRFToken(); csrf != "" {
		h.Set("X-CSRFToken", csrf)
	}
	if cookieHeader := s.CookieHeader(); cookieHeader != "" {
		h.Set("Cookie", cookieHeader)
	}
	return h
}

// DefaultPath returns the OS-standard user config path for session.json.
func DefaultPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return "session.json"
	}
	return filepath.Join(configDir, "ig-scraper", "session.json")
}

// Load resolves Instagram session cookies using the standard precedence:
// 1. Explicit sessionPath (when non-empty)
// 2. Environment variables IG_SESSION_ID (+ optional IG_CSRF_TOKEN, IG_DS_USER_ID)
// 3. Default OS config session.json (falling back to ./session.json if present)
func Load(explicitPath string) Info {
	if explicitPath != "" {
		if info, ok := loadFromFile(explicitPath); ok {
			return info
		}
	}

	if envSessionID := strings.TrimSpace(os.Getenv("IG_SESSION_ID")); envSessionID != "" {
		cookies := map[string]string{"sessionid": envSessionID}
		if csrf := strings.TrimSpace(os.Getenv("IG_CSRF_TOKEN")); csrf != "" {
			cookies["csrftoken"] = csrf
		}
		if dsUID := strings.TrimSpace(os.Getenv("IG_DS_USER_ID")); dsUID != "" {
			cookies["ds_user_id"] = dsUID
		}
		return Info{
			Cookies: cookies,
			Source:  "env:IG_SESSION_ID",
		}
	}

	if explicitPath == "" {
		if info, ok := loadFromFile(DefaultPath()); ok {
			return info
		}
		if info, ok := loadFromFile("session.json"); ok {
			return info
		}
	}

	return Info{
		Cookies: map[string]string{},
		Source:  "none",
	}
}

type playwrightStorageState struct {
	Cookies []struct {
		Name   string `json:"name"`
		Value  string `json:"value"`
		Domain string `json:"domain"`
	} `json:"cookies"`
}

func loadFromFile(path string) (Info, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Info{}, false
	}

	cookies := make(map[string]string)
	var username string

	// Try Playwright storage_state format first: {"cookies": [{"name": ..., "value": ..., "domain": ...}]}
	var state playwrightStorageState
	if err := json.Unmarshal(data, &state); err == nil && len(state.Cookies) > 0 {
		for _, c := range state.Cookies {
			if c.Name == "" {
				continue
			}
			if c.Domain == "" || strings.Contains(strings.ToLower(c.Domain), "instagram.com") {
				cookies[c.Name] = c.Value
			}
		}
	} else {
		// Fall back to flat {"sessionid": "...", "csrftoken": "...", "_meta": {"username": "..."}} format
		var flat map[string]any
		if err := json.Unmarshal(data, &flat); err != nil {
			return Info{}, false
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

	return Info{
		Cookies:  cookies,
		Username: username,
		Source:   "file:" + path,
		Path:     path,
	}, true
}

// Save writes cookies to path (or DefaultPath() if empty) with 0600 permissions.
func Save(path string, cookies map[string]string) (Info, error) {
	if strings.TrimSpace(cookies["sessionid"]) == "" {
		return Info{}, errors.New("sessionid cookie is required")
	}
	if path == "" {
		path = DefaultPath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return Info{}, fmt.Errorf("create session directory: %w", err)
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
		return Info{}, fmt.Errorf("marshal session: %w", err)
	}

	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return Info{}, fmt.Errorf("write session file: %w", err)
	}

	return Info{
		Cookies: clean,
		Source:  "file:" + path,
		Path:    path,
	}, nil
}

// SaveMetadata persists verified account metadata (username and optional ds_user_id)
// into an existing saved session file without disturbing stored cookies.
// Metadata is stored under a non-string "_meta" object so CookieHeader() and older
// readers ignore it as a cookie.
func SaveMetadata(path, username, userID string) error {
	username = strings.TrimSpace(username)
	userID = strings.TrimSpace(userID)
	if path == "" || (username == "" && userID == "") {
		return nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read session file: %w", err)
	}

	// Only update flat JSON session files (skip Playwright storage_state files).
	var state playwrightStorageState
	if err := json.Unmarshal(data, &state); err == nil && len(state.Cookies) > 0 {
		return nil
	}

	var flat map[string]any
	if err := json.Unmarshal(data, &flat); err != nil {
		return fmt.Errorf("parse session file: %w", err)
	}
	if flat == nil {
		flat = make(map[string]any)
	}

	if userID != "" {
		if existing, _ := flat["ds_user_id"].(string); strings.TrimSpace(existing) == "" {
			flat["ds_user_id"] = userID
		}
	}

	if username != "" {
		meta, _ := flat["_meta"].(map[string]any)
		if meta == nil {
			meta = make(map[string]any)
		}
		meta["username"] = username
		flat["_meta"] = meta
	}

	encoded, err := json.MarshalIndent(flat, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session metadata: %w", err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return fmt.Errorf("write session file: %w", err)
	}
	return nil
}

// Clear removes the saved session file at path (or DefaultPath() if empty).
func Clear(path string) error {
	if path == "" {
		path = DefaultPath()
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove session file: %w", err)
	}
	return nil
}

// FetchCSRFToken performs a lightweight GET to instagram.com to obtain a fresh csrftoken cookie.
func FetchCSRFToken(ctx context.Context, client *http.Client, sessionID string) (string, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.instagram.com/", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	if sessionID != "" {
		req.Header.Set("Cookie", "sessionid="+sessionID)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	for _, c := range resp.Cookies() {
		if c.Name == "csrftoken" && c.Value != "" {
			return c.Value, nil
		}
	}
	return "", nil
}

// Verify checks whether the session is currently accepted by Instagram.
// It first inspects Instagram's web home page for the authenticated PolarisViewer
// payload (which works reliably for web sessions and returns the account username),
// and falls back to the legacy current_user API endpoint if needed.
func Verify(ctx context.Context, info Info, client *http.Client) VerificationResult {
	if !info.IsAuthenticated() {
		return VerificationResult{
			Valid:   false,
			Message: "No sessionid cookie found.",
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

	if res, handled := verifyViaWebHome(ctx, info, client); handled {
		return res
	}
	return verifyViaCurrentUserAPI(ctx, info, client)
}

func verifyViaWebHome(ctx context.Context, info Info, client *http.Client) (VerificationResult, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.instagram.com/", nil)
	if err != nil {
		return VerificationResult{Valid: false, Message: err.Error()}, true
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if cookieHeader := info.CookieHeader(); cookieHeader != "" {
		req.Header.Set("Cookie", cookieHeader)
	}

	resp, err := client.Do(req)
	if err != nil {
		return VerificationResult{Valid: false, Message: fmt.Sprintf("Network error: %v", err)}, true
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := strings.ToLower(resp.Header.Get("Location"))
		if strings.Contains(loc, "/accounts/login") {
			return VerificationResult{Valid: false, Message: "Session expired (redirected to login)."}, true
		}
		if strings.Contains(loc, "/challenge") || strings.Contains(loc, "/checkpoint") {
			return VerificationResult{Valid: false, Message: "Instagram requires a security checkpoint in your browser."}, true
		}
		return VerificationResult{}, false
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return VerificationResult{Valid: false, Message: fmt.Sprintf("Session rejected (HTTP %d).", resp.StatusCode)}, true
	}
	if resp.StatusCode != http.StatusOK {
		return VerificationResult{}, false
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return VerificationResult{}, false
	}

	username, uid, found := parsePolarisViewer(string(body))
	if !found {
		return VerificationResult{}, false
	}
	if username == "" {
		return VerificationResult{Valid: false, Message: "Session expired or logged out."}, true
	}
	if uid == "" {
		uid = info.UserID()
	}
	return VerificationResult{
		Valid:    true,
		Username: username,
		UserID:   uid,
		Message:  "Session is active.",
	}, true
}

// parsePolarisViewer extracts the logged-in viewer's username and ID from Instagram's
// server-rendered PolarisViewer config block in https://www.instagram.com/ HTML.
// When PolarisViewer is present with "data":null, found is true and username is empty.
func parsePolarisViewer(html string) (username, userID string, found bool) {
	const marker = `"PolarisViewer"`
	offset := 0
	for {
		idx := strings.Index(html[offset:], marker)
		if idx < 0 {
			return "", "", false
		}
		pos := offset + idx + len(marker)
		rest := strings.TrimLeft(html[pos:], " \t\r\n")
		if !strings.HasPrefix(rest, ",") {
			offset = pos
			continue
		}
		rest = strings.TrimLeft(rest[1:], " \t\r\n")
		if !strings.HasPrefix(rest, "[]") {
			offset = pos
			continue
		}
		rest = strings.TrimLeft(rest[2:], " \t\r\n")
		if !strings.HasPrefix(rest, ",") {
			offset = pos
			continue
		}
		rest = strings.TrimLeft(rest[1:], " \t\r\n")
		if !strings.HasPrefix(rest, "{") {
			offset = pos
			continue
		}

		var viewer struct {
			ID   any `json:"id"`
			Data *struct {
				ID       any    `json:"id"`
				Username string `json:"username"`
			} `json:"data"`
		}
		if err := json.NewDecoder(strings.NewReader(rest)).Decode(&viewer); err != nil {
			offset = pos
			continue
		}
		if viewer.Data == nil {
			return "", "", true
		}
		u := strings.TrimSpace(viewer.Data.Username)
		var uid string
		if viewer.Data.ID != nil {
			uid = strings.TrimSpace(fmt.Sprint(viewer.Data.ID))
		} else if viewer.ID != nil {
			uid = strings.TrimSpace(fmt.Sprint(viewer.ID))
		}
		return u, uid, true
	}
}

func verifyViaCurrentUserAPI(ctx context.Context, info Info, client *http.Client) VerificationResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.instagram.com/api/v1/accounts/current_user/?edit=true", nil)
	if err != nil {
		return VerificationResult{Valid: false, Message: err.Error()}
	}
	req.Header = info.BuildAPIHeaders("https://www.instagram.com/")

	resp, err := client.Do(req)
	if err != nil {
		return VerificationResult{Valid: false, Message: fmt.Sprintf("Network error: %v", err)}
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return VerificationResult{Valid: false, Message: "Session expired (redirected to login)."}
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return VerificationResult{Valid: false, Message: fmt.Sprintf("Session rejected (HTTP %d).", resp.StatusCode)}
	}
	if resp.StatusCode != http.StatusOK {
		return VerificationResult{Valid: false, Message: fmt.Sprintf("Unexpected HTTP %d from Instagram.", resp.StatusCode)}
	}

	var payload struct {
		Status string `json:"status"`
		User   struct {
			Username string `json:"username"`
			PK       any    `json:"pk"`
		} `json:"user"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return VerificationResult{Valid: false, Message: "Instagram returned non-JSON response (session may be expired)."}
	}
	if payload.User.Username == "" && payload.Status != "ok" {
		return VerificationResult{Valid: false, Message: "Session is invalid or requires re-authentication."}
	}

	uid := info.UserID()
	if payload.User.PK != nil {
		uid = fmt.Sprint(payload.User.PK)
	}
	return VerificationResult{
		Valid:    true,
		Username: payload.User.Username,
		UserID:   uid,
		Message:  "Session is active.",
	}
}
