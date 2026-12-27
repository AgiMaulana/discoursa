package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/AgiMaulana/discoursa/internal/engine"
	"github.com/AgiMaulana/discoursa/internal/engine/xsource"
	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/history"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// SessionStatus is returned to the GUI frontend to render the auth badge and modal.
type SessionStatus struct {
	Authenticated     bool   `json:"authenticated"`
	Source            string `json:"source"`
	Path              string `json:"path"`
	HasCSRF           bool   `json:"has_csrf"`
	Username          string `json:"username"`
	UserID            string `json:"user_id"`
	BrowserPath       string `json:"browser_path"`
	HasBrowserProfile bool   `json:"has_browser_profile"`
	BrowserProfileDir string `json:"browser_profile_dir"`
	Verified          bool   `json:"verified"`
	Message           string `json:"message"`
}

// URLValidation reports offline shortcode parsing feedback for the URL input field.
type URLValidation struct {
	Valid        bool   `json:"valid"`
	Platform     string `json:"platform,omitempty"`
	Shortcode    string `json:"shortcode,omitempty"`
	CanonicalURL string `json:"canonical_url,omitempty"`
	Error        string `json:"error,omitempty"`
}

// ScrapeRequest is sent by the GUI when the user clicks "Scrape Comments".
type ScrapeRequest struct {
	PostURL        string   `json:"post_url"`
	Platform       string   `json:"platform,omitempty"`
	Limit          int      `json:"limit"`
	IncludeReplies bool     `json:"include_replies"`
	Engine         string   `json:"engine"`
	Headed         bool     `json:"headed"`
	Formats        []string `json:"formats"`
	OutputDir      string   `json:"output_dir"`
}

// ScrapeResponse is returned to the GUI when a scrape finishes.
type ScrapeResponse struct {
	Metadata  models.Metadata     `json:"metadata"`
	Comments  []models.Comment    `json:"comments"`
	Files     []string            `json:"files"`
	HistoryID string              `json:"history_id,omitempty"`
	Diff      *history.DiffResult `json:"diff,omitempty"`
}

// BatchURLValidation reports validation status for multi-line batch URLs.
type BatchURLValidation struct {
	ValidCount   int      `json:"valid_count"`
	InvalidCount int      `json:"invalid_count"`
	Shortcodes   []string `json:"shortcodes"`
	InvalidLines []string `json:"invalid_lines,omitempty"`
}

// BatchScrapeRequest runs a sequential multi-post campaign scrape.
type BatchScrapeRequest struct {
	CampaignName   string   `json:"campaign_name"`
	PostURLs       []string `json:"post_urls"`
	Limit          int      `json:"limit"`
	IncludeReplies bool     `json:"include_replies"`
	Engine         string   `json:"engine"`
	Headed         bool     `json:"headed"`
	Formats        []string `json:"formats"`
	OutputDir      string   `json:"output_dir"`
	DelayBetween   int      `json:"delay_between"`
}

// BatchProgressEvent is emitted to the frontend during multi-post batch scrapes.
type BatchProgressEvent struct {
	PostIndex    int    `json:"post_index"`
	TotalPosts   int    `json:"total_posts"`
	Shortcode    string `json:"shortcode"`
	Status       string `json:"status"` // "running", "done", "error"
	ScrapedCount int    `json:"scraped_count"`
	Message      string `json:"message,omitempty"`
}

// BatchScrapeResponse is returned to the GUI when a campaign batch completes.
type BatchScrapeResponse struct {
	CampaignName string                 `json:"campaign_name"`
	Metadata     models.Metadata        `json:"metadata"`
	Posts        []exporter.PostSummary `json:"posts"`
	Comments     []models.Comment       `json:"comments"`
	Files        []string               `json:"files"`
	HistoryID    string                 `json:"history_id,omitempty"`
}

// CuratedExportRequest exports a filtered or starred subset of comments with optional anonymization/triage metadata.
type CuratedExportRequest struct {
	Comments    []models.Comment                     `json:"comments"`
	Metadata    models.Metadata                      `json:"metadata"`
	Formats     []string                             `json:"formats"`
	OutputDir   string                               `json:"output_dir"`
	Suffix      string                               `json:"suffix"`
	FilterLabel string                               `json:"filter_label"`
	Anonymize   bool                                 `json:"anonymize"`
	TriageTags  map[string]exporter.TriageExportInfo `json:"triage_tags,omitempty"`
}

// AIInsightsRunRequest triggers in-app AI sentiment & aspect analysis.
type AIInsightsRunRequest struct {
	Comments            []models.Comment `json:"comments"`
	Metadata            models.Metadata  `json:"metadata"`
	BrandHandle         string           `json:"brand_handle"`
	AnonymizeBeforeSend bool             `json:"anonymize_before_send"`
	MaxSubstantive      int              `json:"max_substantive"`
}

// ACPAttachResult reports the verified ACP agent attached for zero-API-key AI Insights.
type ACPAttachResult struct {
	Config  insights.PublicConfig `json:"config"`
	Agent   insights.ACPAgentInfo `json:"agent"`
	Message string                `json:"message"`
}

// App exposes Go core functionality to the Wails desktop frontend.
type App struct {
	ctx                context.Context
	sessionPath        string
	browserProfileDir  string
	xSessionPath       string
	xBrowserProfileDir string
	historyStore       *history.Store
	aiConfigStore     *insights.ConfigStore
	dbStore           *store.Store
	dbPath            string
	activeWorkspaceID string
	activeCampaignID  string

	mu             sync.Mutex
	scrapeCancel   context.CancelFunc
	loginCancel    context.CancelFunc
	insightsCancel context.CancelFunc
}

// NewApp creates a new Wails App instance.
func NewApp() *App {
	return &App{
		historyStore:      history.NewStore(""),
		aiConfigStore:     insights.NewConfigStore(""),
		activeWorkspaceID: store.DefaultWorkspaceID,
	}
}

func (a *App) store() *history.Store {
	if a.historyStore == nil {
		a.historyStore = history.NewStore("")
	}
	return a.historyStore
}

func (a *App) aiStore() *insights.ConfigStore {
	if a.aiConfigStore == nil {
		a.aiConfigStore = insights.NewConfigStore("")
	}
	return a.aiConfigStore
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if st, err := a.toolkitStore(); err == nil && st != nil {
		_, _ = st.MigrateLegacyHistory("")
	}
}

func (a *App) shutdown(ctx context.Context) {
	a.CancelScrape()
	a.CancelLogin()
	a.CancelAIInsights()
	if a.dbStore != nil {
		_ = a.dbStore.Close()
	}
}

func (a *App) effectiveContext() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *App) effectiveBrowserProfileDir() string {
	if strings.TrimSpace(a.browserProfileDir) != "" {
		return a.browserProfileDir
	}
	return engine.DefaultBrowserProfileDir()
}

func (a *App) effectiveXBrowserProfileDir() string {
	if strings.TrimSpace(a.xBrowserProfileDir) != "" {
		return a.xBrowserProfileDir
	}
	return xsource.DefaultBrowserProfileDir()
}

// DefaultOutputDir returns ~/Downloads/ig-scraper (or ./output fallback).
func (a *App) DefaultOutputDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "output"
	}
	return filepath.Join(home, "Downloads", "ig-scraper")
}

// GetAppInfo returns the installed app version, license, repository, and appreciation URLs.
func (a *App) GetAppInfo() AppInfo {
	ver, rev, built := resolveBuildMetadata()
	return AppInfo{
		Name:          AppName,
		Version:       ver,
		Commit:        rev,
		BuildDate:     built,
		License:       AppLicense,
		Author:        AppAuthor,
		IsFree:        true,
		RepoURL:       RepoURL,
		AppreciateURL: AppreciateURL,
	}
}

func (a *App) emitOpenAbout() {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "app:open-about")
	}
}

func (a *App) hideApp() {
	if a.ctx != nil {
		runtime.Hide(a.ctx)
	}
}

func (a *App) quitApp() {
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

// GetSessionStatus inspects the saved session (and optionally verifies it live).
func (a *App) GetSessionStatus(verify bool) SessionStatus {
	sess := session.Load(a.sessionPath)
	profileDir := a.effectiveBrowserProfileDir()
	st := SessionStatus{
		Authenticated:     sess.IsAuthenticated(),
		Source:            sess.Source,
		Path:              sess.Path,
		HasCSRF:           sess.CSRFToken() != "",
		Username:          sess.Username,
		UserID:            sess.UserID(),
		BrowserPath:       engine.FindSystemBrowser(),
		HasBrowserProfile: engine.HasBrowserProfileAt(profileDir),
		BrowserProfileDir: profileDir,
	}
	if st.Path == "" {
		st.Path = session.DefaultPath()
	}

	if verify && sess.IsAuthenticated() {
		ver := session.Verify(a.effectiveContext(), sess, nil)
		st.Verified = ver.Valid
		if ver.Username != "" {
			st.Username = ver.Username
		}
		if ver.UserID != "" {
			st.UserID = ver.UserID
		}
		st.Message = ver.Message
		if ver.Valid && sess.Path != "" &&
			((ver.Username != "" && ver.Username != sess.Username) ||
				(ver.UserID != "" && sess.UserID() == "")) {
			_ = session.SaveMetadata(sess.Path, ver.Username, ver.UserID)
		}
	}
	return st
}

// ImportBrowserSession imports an existing Instagram session directly from the
// user's installed browser cookie store (Chrome, Brave, Edge, Firefox, Safari, Opera).
func (a *App) ImportBrowserSession(browser string) (SessionStatus, error) {
	targetPath := a.sessionPath
	if targetPath == "" {
		targetPath = session.DefaultPath()
	}
	sess, browserLabel, err := session.ImportFromBrowsers(a.effectiveContext(), targetPath, browser, nil)
	if err != nil {
		return SessionStatus{}, err
	}

	ver := session.Verify(a.effectiveContext(), sess, nil)
	if ver.Valid && sess.Path != "" && (ver.Username != "" || ver.UserID != "") {
		_ = session.SaveMetadata(sess.Path, ver.Username, ver.UserID)
	}
	msg := fmt.Sprintf("Imported from %s.", browserLabel)
	if !ver.Valid && ver.Message != "" {
		msg = fmt.Sprintf("Imported from %s, but live check reported: %s", browserLabel, ver.Message)
	}
	userID := sess.UserID()
	if ver.UserID != "" {
		userID = ver.UserID
	}
	profileDir := a.effectiveBrowserProfileDir()
	return SessionStatus{
		Authenticated:     sess.IsAuthenticated(),
		Source:            sess.Source,
		Path:              sess.Path,
		HasCSRF:           sess.CSRFToken() != "",
		Username:          ver.Username,
		UserID:            userID,
		BrowserPath:       engine.FindSystemBrowser(),
		HasBrowserProfile: engine.HasBrowserProfileAt(profileDir),
		BrowserProfileDir: profileDir,
		Verified:          ver.Valid,
		Message:           msg,
	}, nil
}

// LoginWithBrowser launches the user's installed Chromium browser to Instagram login
// using a persistent app-managed profile and captures the session cookies via CDP.
func (a *App) LoginWithBrowser() (SessionStatus, error) {
	loginCtx, cancel := context.WithCancel(a.effectiveContext())
	a.mu.Lock()
	if a.loginCancel != nil {
		a.loginCancel()
	}
	a.loginCancel = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.loginCancel = nil
		a.mu.Unlock()
	}()

	targetPath := a.sessionPath
	if targetPath == "" {
		targetPath = session.DefaultPath()
	}
	sess, err := engine.InteractiveLogin(loginCtx, targetPath, 5*time.Minute)
	if err != nil {
		return SessionStatus{}, err
	}

	ver := session.Verify(a.effectiveContext(), sess, nil)
	if ver.Valid && sess.Path != "" && (ver.Username != "" || ver.UserID != "") {
		_ = session.SaveMetadata(sess.Path, ver.Username, ver.UserID)
	}
	userID := sess.UserID()
	if ver.UserID != "" {
		userID = ver.UserID
	}
	profileDir := a.effectiveBrowserProfileDir()
	return SessionStatus{
		Authenticated:     sess.IsAuthenticated(),
		Source:            sess.Source,
		Path:              sess.Path,
		HasCSRF:           sess.CSRFToken() != "",
		Username:          ver.Username,
		UserID:            userID,
		BrowserPath:       engine.FindSystemBrowser(),
		HasBrowserProfile: engine.HasBrowserProfileAt(profileDir),
		BrowserProfileDir: profileDir,
		Verified:          ver.Valid,
		Message:           ver.Message,
	}, nil
}

// CancelLogin cancels an in-progress browser login.
func (a *App) CancelLogin() {
	a.mu.Lock()
	cancel := a.loginCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// SaveManualSession validates and saves manually entered IG_SESSION_ID and optional IG_CSRF_TOKEN.
func (a *App) SaveManualSession(sessionID, csrfToken string) (SessionStatus, error) {
	sessionID = strings.TrimSpace(sessionID)
	csrfToken = strings.TrimSpace(csrfToken)
	if sessionID == "" {
		return SessionStatus{}, errors.New("Session ID is required")
	}

	if csrfToken == "" {
		if fetched, err := session.FetchCSRFToken(a.effectiveContext(), nil, sessionID); err == nil && fetched != "" {
			csrfToken = fetched
		}
	}

	cookies := map[string]string{"sessionid": sessionID}
	if csrfToken != "" {
		cookies["csrftoken"] = csrfToken
	}

	targetPath := a.sessionPath
	if targetPath == "" {
		targetPath = session.DefaultPath()
	}
	sess, err := session.Save(targetPath, cookies)
	if err != nil {
		return SessionStatus{}, err
	}

	ver := session.Verify(a.effectiveContext(), sess, nil)
	if ver.Valid && sess.Path != "" && (ver.Username != "" || ver.UserID != "") {
		_ = session.SaveMetadata(sess.Path, ver.Username, ver.UserID)
	}
	userID := sess.UserID()
	if ver.UserID != "" {
		userID = ver.UserID
	}
	profileDir := a.effectiveBrowserProfileDir()
	return SessionStatus{
		Authenticated:     sess.IsAuthenticated(),
		Source:            sess.Source,
		Path:              sess.Path,
		HasCSRF:           sess.CSRFToken() != "",
		Username:          ver.Username,
		UserID:            userID,
		BrowserPath:       engine.FindSystemBrowser(),
		HasBrowserProfile: engine.HasBrowserProfileAt(profileDir),
		BrowserProfileDir: profileDir,
		Verified:          ver.Valid,
		Message:           ver.Message,
	}, nil
}

// Logout deletes the locally saved session file (keeps the persistent browser profile).
func (a *App) Logout() error {
	return session.Clear(a.sessionPath)
}

// ResetBrowserProfile deletes only the persistent browser profile directory.
func (a *App) ResetBrowserProfile() (SessionStatus, error) {
	a.CancelLogin()
	if err := engine.ResetBrowserProfileAt(a.effectiveBrowserProfileDir()); err != nil {
		return SessionStatus{}, err
	}
	return a.GetSessionStatus(false), nil
}

// ResetLoginState clears both the saved session file and the persistent browser
// profile so the user can start completely fresh (e.g. if Instagram refused the session).
func (a *App) ResetLoginState() (SessionStatus, error) {
	a.CancelLogin()
	if err := session.Clear(a.sessionPath); err != nil {
		return SessionStatus{}, err
	}
	if err := engine.ResetBrowserProfileAt(a.effectiveBrowserProfileDir()); err != nil {
		return SessionStatus{}, err
	}
	return a.GetSessionStatus(false), nil
}

// GetXSessionStatus inspects the saved X (Twitter) session and optionally verifies it live.
func (a *App) GetXSessionStatus(verify bool) SessionStatus {
	sess := xsource.LoadSession(a.xSessionPath)
	profileDir := a.effectiveXBrowserProfileDir()
	st := SessionStatus{
		Authenticated:     xsource.IsAuthenticated(sess),
		Source:            sess.Source,
		Path:              sess.Path,
		HasCSRF:           strings.TrimSpace(sess.Cookies["ct0"]) != "",
		Username:          sess.Username,
		BrowserPath:       engine.FindSystemBrowser(),
		HasBrowserProfile: xsource.HasBrowserProfileAt(profileDir),
		BrowserProfileDir: profileDir,
	}
	if st.Path == "" {
		st.Path = xsource.DefaultSessionPath()
	}

	if verify && xsource.IsAuthenticated(sess) {
		ver := xsource.VerifySession(a.effectiveContext(), sess, nil)
		st.Verified = ver.Valid
		if ver.Username != "" {
			st.Username = ver.Username
		}
		if ver.UserID != "" {
			st.UserID = ver.UserID
		}
		st.Message = ver.Message
		if ver.Valid && sess.Path != "" && ver.Username != "" && ver.Username != sess.Username {
			_ = xsource.SaveSessionMetadata(sess.Path, ver.Username, ver.UserID)
		}
	}
	return st
}

// ImportXBrowserSession imports an existing X (x.com / twitter.com) session directly from
// the user's installed browser cookie store (Chrome, Brave, Edge, Firefox, Safari, Opera).
func (a *App) ImportXBrowserSession(browser string) (SessionStatus, error) {
	targetPath := a.xSessionPath
	if targetPath == "" {
		targetPath = xsource.DefaultSessionPath()
	}
	sess, browserLabel, err := xsource.ImportFromBrowsers(a.effectiveContext(), targetPath, browser, nil)
	if err != nil {
		return SessionStatus{}, err
	}

	ver := xsource.VerifySession(a.effectiveContext(), sess, nil)
	if ver.Valid && sess.Path != "" && (ver.Username != "" || ver.UserID != "") {
		_ = xsource.SaveSessionMetadata(sess.Path, ver.Username, ver.UserID)
	}
	msg := fmt.Sprintf("Imported from %s.", browserLabel)
	if !ver.Valid && ver.Message != "" {
		msg = fmt.Sprintf("Imported from %s, but live check reported: %s", browserLabel, ver.Message)
	}
	profileDir := a.effectiveXBrowserProfileDir()
	return SessionStatus{
		Authenticated:     xsource.IsAuthenticated(sess),
		Source:            sess.Source,
		Path:              sess.Path,
		HasCSRF:           strings.TrimSpace(sess.Cookies["ct0"]) != "",
		Username:          ver.Username,
		UserID:            ver.UserID,
		BrowserPath:       engine.FindSystemBrowser(),
		HasBrowserProfile: xsource.HasBrowserProfileAt(profileDir),
		BrowserProfileDir: profileDir,
		Verified:          ver.Valid,
		Message:           msg,
	}, nil
}

// LoginXWithBrowser launches the user's installed Chromium browser to X's login page
// using a persistent app-managed profile and captures auth_token + ct0 cookies via CDP.
func (a *App) LoginXWithBrowser() (SessionStatus, error) {
	loginCtx, cancel := context.WithCancel(a.effectiveContext())
	a.mu.Lock()
	if a.loginCancel != nil {
		a.loginCancel()
	}
	a.loginCancel = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.loginCancel = nil
		a.mu.Unlock()
	}()

	targetPath := a.xSessionPath
	if targetPath == "" {
		targetPath = xsource.DefaultSessionPath()
	}
	profileDir := a.effectiveXBrowserProfileDir()
	sess, err := xsource.InteractiveLoginAt(loginCtx, engine.FindSystemBrowser(), profileDir, targetPath, 5*time.Minute)
	if err != nil {
		return SessionStatus{}, err
	}

	ver := xsource.VerifySession(a.effectiveContext(), sess, nil)
	if ver.Valid && sess.Path != "" && (ver.Username != "" || ver.UserID != "") {
		_ = xsource.SaveSessionMetadata(sess.Path, ver.Username, ver.UserID)
	}
	return SessionStatus{
		Authenticated:     xsource.IsAuthenticated(sess),
		Source:            sess.Source,
		Path:              sess.Path,
		HasCSRF:           strings.TrimSpace(sess.Cookies["ct0"]) != "",
		Username:          ver.Username,
		UserID:            ver.UserID,
		BrowserPath:       engine.FindSystemBrowser(),
		HasBrowserProfile: xsource.HasBrowserProfileAt(profileDir),
		BrowserProfileDir: profileDir,
		Verified:          ver.Valid,
		Message:           ver.Message,
	}, nil
}

// SaveManualXSession validates and saves manually entered X auth_token and ct0 cookies.
func (a *App) SaveManualXSession(authToken, ct0 string) (SessionStatus, error) {
	authToken = strings.TrimSpace(authToken)
	ct0 = strings.TrimSpace(ct0)
	if authToken == "" || ct0 == "" {
		return SessionStatus{}, errors.New("both auth_token and ct0 cookies are required for X")
	}

	targetPath := a.xSessionPath
	if targetPath == "" {
		targetPath = xsource.DefaultSessionPath()
	}
	sess, err := xsource.SaveSession(targetPath, map[string]string{
		"auth_token": authToken,
		"ct0":        ct0,
	})
	if err != nil {
		return SessionStatus{}, err
	}

	ver := xsource.VerifySession(a.effectiveContext(), sess, nil)
	if ver.Valid && sess.Path != "" && (ver.Username != "" || ver.UserID != "") {
		_ = xsource.SaveSessionMetadata(sess.Path, ver.Username, ver.UserID)
	}
	profileDir := a.effectiveXBrowserProfileDir()
	return SessionStatus{
		Authenticated:     xsource.IsAuthenticated(sess),
		Source:            sess.Source,
		Path:              sess.Path,
		HasCSRF:           strings.TrimSpace(sess.Cookies["ct0"]) != "",
		Username:          ver.Username,
		UserID:            ver.UserID,
		BrowserPath:       engine.FindSystemBrowser(),
		HasBrowserProfile: xsource.HasBrowserProfileAt(profileDir),
		BrowserProfileDir: profileDir,
		Verified:          ver.Valid,
		Message:           ver.Message,
	}, nil
}

// LogoutX deletes the locally saved X session file (keeps the persistent X browser profile).
func (a *App) LogoutX() error {
	return xsource.ClearSession(a.xSessionPath)
}

// ResetXBrowserProfile deletes only the persistent X browser profile directory.
func (a *App) ResetXBrowserProfile() (SessionStatus, error) {
	a.CancelLogin()
	if err := xsource.ResetBrowserProfileAt(a.effectiveXBrowserProfileDir()); err != nil {
		return SessionStatus{}, err
	}
	return a.GetXSessionStatus(false), nil
}

// ResetXLoginState clears both the saved X session file and the persistent X browser profile.
func (a *App) ResetXLoginState() (SessionStatus, error) {
	a.CancelLogin()
	if err := xsource.ClearSession(a.xSessionPath); err != nil {
		return SessionStatus{}, err
	}
	if err := xsource.ResetBrowserProfileAt(a.effectiveXBrowserProfileDir()); err != nil {
		return SessionStatus{}, err
	}
	return a.GetXSessionStatus(false), nil
}

// ValidatePostURL checks whether the user's pasted URL or ID is valid offline using auto-detection.
func (a *App) ValidatePostURL(raw string) URLValidation {
	return a.ValidatePostURLForPlatform(raw, "")
}

// ValidatePostURLForPlatform checks whether raw is a valid target for the selected platform
// (or auto-detects when platform is empty or "auto").
func (a *App) ValidatePostURLForPlatform(raw, platform string) URLValidation {
	p := engine.NormalizePlatform(platform)
	target, err := engine.ParseTarget(raw, p)
	if err != nil {
		return URLValidation{Valid: false, Error: err.Error()}
	}
	return URLValidation{
		Valid:        true,
		Platform:     string(target.Platform),
		Shortcode:    target.ID,
		CanonicalURL: target.CanonicalURL,
	}
}

// SelectOutputFolder opens a native OS directory picker dialog.
func (a *App) SelectOutputFolder() (string, error) {
	if a.ctx == nil {
		return a.DefaultOutputDir(), nil
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Choose Export Folder",
		DefaultDirectory: a.DefaultOutputDir(),
	})
	if err != nil {
		return "", err
	}
	return dir, nil
}

// StartScrape runs the scraper and exports results to the requested formats.
func (a *App) StartScrape(req ScrapeRequest) (*ScrapeResponse, error) {
	reqPlatform := engine.NormalizePlatform(req.Platform)
	target, err := engine.ParseTarget(req.PostURL, reqPlatform)
	if err != nil && reqPlatform != models.PlatformAuto {
		// If the user pasted a full URL belonging to another supported platform while
		// a different source tab was selected, auto-resolve by host instead of failing.
		if autoTarget, autoErr := engine.ParseTarget(req.PostURL, models.PlatformAuto); autoErr == nil && autoTarget.Platform != reqPlatform {
			target = autoTarget
			err = nil
		}
	}
	if err != nil {
		return nil, err
	}

	var formats []models.ExportFormat
	for _, f := range req.Formats {
		ef := models.ExportFormat(strings.ToLower(strings.TrimSpace(f)))
		if exporter.IsSupportedFormat(ef) {
			formats = append(formats, ef)
		}
	}
	if len(formats) == 0 {
		formats = []models.ExportFormat{models.FormatXLSX}
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = a.DefaultOutputDir()
	}

	engType := models.EngineType(strings.ToLower(strings.TrimSpace(req.Engine)))
	if engType == "" {
		engType = models.EngineAuto
	}

	cfg := models.DefaultScrapeConfig(req.PostURL)
	cfg.Platform = target.Platform
	cfg.Limit = req.Limit
	cfg.IncludeReplies = req.IncludeReplies
	cfg.Engine = engType
	if target.Platform == models.PlatformX {
		cfg.SessionPath = a.xSessionPath
	} else {
		cfg.SessionPath = a.sessionPath
	}
	cfg.Headed = req.Headed

	scrapeCtx, cancel := context.WithCancel(a.effectiveContext())
	a.mu.Lock()
	if a.scrapeCancel != nil {
		a.scrapeCancel()
	}
	a.scrapeCancel = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.scrapeCancel = nil
		a.mu.Unlock()
	}()

	onProgress := func(ev models.ProgressEvent) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "scrape:progress", ev)
		}
	}

	result, err := engine.Scrape(scrapeCtx, cfg, nil, onProgress)
	if err != nil {
		return nil, err
	}

	// Check previous snapshot before saving the new one to compute "New Since Last Check"
	var diff *history.DiffResult
	if prev, perr := a.store().FindLatestForShortcode(target.ID); perr == nil && prev != nil {
		diff = history.ComputeDiff(prev, result.Comments)
	}

	prefix := "ig"
	switch target.Platform {
	case models.PlatformYouTube:
		prefix = "yt"
	case models.PlatformX:
		prefix = "x"
	case models.PlatformTikTok:
		prefix = "tt"
	case models.PlatformThreads:
		prefix = "threads"
	}
	timestamp := time.Now().Format("20060102_150405")
	basePath := filepath.Join(outputDir, fmt.Sprintf("%s_%s_%s", prefix, target.ID, timestamp))
	written, err := exporter.ExportResult(result, basePath, formats)
	if err != nil {
		return nil, err
	}

	var historyID string
	if entry, herr := a.store().SavePostSnapshot(result, written); herr == nil {
		historyID = entry.ID
	}
	a.persistScrapeToToolkitStore(result, written, historyID)

	meta := result.Metadata()
	meta.CollectedAt = time.Now().UTC().Format(time.RFC3339)
	meta.SourceType = "live_scrape"
	return &ScrapeResponse{
		Metadata:  meta,
		Comments:  result.Comments,
		Files:     written,
		HistoryID: historyID,
		Diff:      diff,
	}, nil
}

// ValidateBatchURLs validates newline-separated Instagram, YouTube, or X URLs offline.
func (a *App) ValidateBatchURLs(raw string) BatchURLValidation {
	res := BatchURLValidation{}
	seen := make(map[string]struct{})
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		target, err := engine.ParseTarget(trimmed, models.PlatformAuto)
		if err != nil {
			res.InvalidCount++
			res.InvalidLines = append(res.InvalidLines, trimmed)
			continue
		}
		if _, dup := seen[target.ID]; dup {
			continue
		}
		seen[target.ID] = struct{}{}
		res.ValidCount++
		res.Shortcodes = append(res.Shortcodes, target.ID)
	}
	return res
}

// StartBatchScrape sequentially scrapes multiple posts into a unified Campaign Workbook.
func (a *App) StartBatchScrape(req BatchScrapeRequest) (*BatchScrapeResponse, error) {
	if len(req.PostURLs) == 0 {
		return nil, errors.New("paste at least one supported post or video URL")
	}

	var formats []models.ExportFormat
	for _, f := range req.Formats {
		ef := models.ExportFormat(strings.ToLower(strings.TrimSpace(f)))
		if exporter.IsSupportedFormat(ef) {
			formats = append(formats, ef)
		}
	}
	if len(formats) == 0 {
		formats = []models.ExportFormat{models.FormatXLSX}
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = a.DefaultOutputDir()
	}

	engType := models.EngineType(strings.ToLower(strings.TrimSpace(req.Engine)))
	if engType == "" {
		engType = models.EngineAuto
	}

	delaySec := req.DelayBetween
	if delaySec <= 0 {
		delaySec = 3
	}

	scrapeCtx, cancel := context.WithCancel(a.effectiveContext())
	a.mu.Lock()
	if a.scrapeCancel != nil {
		a.scrapeCancel()
	}
	a.scrapeCancel = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.scrapeCancel = nil
		a.mu.Unlock()
	}()

	start := time.Now()
	campaignName := strings.TrimSpace(req.CampaignName)
	if campaignName == "" {
		campaignName = defaultCampaignName(req.PostURLs, start)
	}

	campaign := &exporter.CampaignResult{
		CampaignName: campaignName,
		CreatedAt:    time.Now().UTC().Format(time.RFC3339),
	}

	emitBatch := func(ev BatchProgressEvent) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "scrape:batch-progress", ev)
		}
	}

	for i, rawURL := range req.PostURLs {
		target, err := engine.ParseTarget(rawURL, models.PlatformAuto)
		if err != nil {
			msg := err.Error()
			campaign.Posts = append(campaign.Posts, exporter.PostSummary{
				PostURL: rawURL,
				Status:  "error",
				Error:   msg,
			})
			campaign.Warnings = append(campaign.Warnings, fmt.Sprintf("Line %d invalid: %s", i+1, msg))
			continue
		}

		emitBatch(BatchProgressEvent{
			PostIndex:  i + 1,
			TotalPosts: len(req.PostURLs),
			Shortcode:  target.ID,
			Status:     "running",
			Message:    fmt.Sprintf("Post %d of %d (%s)…", i+1, len(req.PostURLs), target.ID),
		})

		cfg := models.DefaultScrapeConfig(target.CanonicalURL)
		cfg.Platform = target.Platform
		cfg.Limit = req.Limit
		cfg.IncludeReplies = req.IncludeReplies
		cfg.Engine = engType
		if target.Platform == models.PlatformX {
			cfg.SessionPath = a.xSessionPath
		} else {
			cfg.SessionPath = a.sessionPath
		}
		cfg.Headed = req.Headed

		postIdx := i + 1
		totalPosts := len(req.PostURLs)
		sc := target.ID
		onProgress := func(ev models.ProgressEvent) {
			emitBatch(BatchProgressEvent{
				PostIndex:    postIdx,
				TotalPosts:   totalPosts,
				Shortcode:    sc,
				Status:       "running",
				ScrapedCount: ev.ScrapedCount,
				Message:      fmt.Sprintf("Post %d/%d (%s): %d comments", postIdx, totalPosts, sc, ev.ScrapedCount),
			})
		}

		res, scrapeErr := engine.Scrape(scrapeCtx, cfg, nil, onProgress)
		if scrapeErr != nil {
			if errors.Is(scrapeErr, context.Canceled) {
				return nil, errors.New("batch scrape cancelled")
			}
			campaign.Posts = append(campaign.Posts, exporter.PostSummary{
				Shortcode: target.ID,
				PostURL:   target.CanonicalURL,
				Status:    "error",
				Error:     scrapeErr.Error(),
			})
			campaign.Warnings = append(campaign.Warnings, fmt.Sprintf("%s: %v", target.ID, scrapeErr))
			emitBatch(BatchProgressEvent{
				PostIndex:  postIdx,
				TotalPosts: totalPosts,
				Shortcode:  sc,
				Status:     "error",
				Message:    scrapeErr.Error(),
			})
		} else {
			campaign.Posts = append(campaign.Posts, exporter.ComputePostSummary(res))
			campaign.CombinedComments = append(campaign.CombinedComments, res.Comments...)
			campaign.Warnings = append(campaign.Warnings, res.Warnings...)
			emitBatch(BatchProgressEvent{
				PostIndex:    postIdx,
				TotalPosts:   totalPosts,
				Shortcode:    sc,
				Status:       "done",
				ScrapedCount: len(res.Comments),
			})
		}

		if i < len(req.PostURLs)-1 {
			select {
			case <-scrapeCtx.Done():
				return nil, errors.New("batch scrape cancelled")
			case <-time.After(time.Duration(delaySec) * time.Second):
			}
		}
	}

	campaign.ElapsedSeconds = float64(int(time.Since(start).Seconds()*10)) / 10
	slug := sanitizeFilenamePart(campaignName)
	if slug == "" {
		slug = "campaign"
	}
	timestamp := time.Now().Format("20060102_150405")
	basePath := filepath.Join(outputDir, fmt.Sprintf("ig_%s_%s", slug, timestamp))
	written, err := exporter.ExportCampaign(campaign, basePath, formats, exporter.ExportOptions{})
	if err != nil {
		return nil, err
	}

	var historyID string
	if entry, herr := a.store().SaveCampaignSnapshot(campaign, written); herr == nil {
		historyID = entry.ID
	}
	a.persistCampaignToToolkitStore(campaign, written, historyID)

	replies := 0
	users := make(map[string]struct{})
	for _, c := range campaign.CombinedComments {
		if c.IsReply {
			replies++
		}
		if c.Username != "" {
			users[strings.ToLower(c.Username)] = struct{}{}
		}
	}

	return &BatchScrapeResponse{
		CampaignName: campaignName,
		Metadata: models.Metadata{
			Shortcode:      campaignName,
			EngineUsed:     "batch",
			ScrapedCount:   len(campaign.CombinedComments),
			ReplyCount:     replies,
			UniqueUsers:    len(users),
			ElapsedSeconds: campaign.ElapsedSeconds,
			Warnings:       campaign.Warnings,
			CollectedAt:    time.Now().UTC().Format(time.RFC3339),
			SourceType:     "live_batch_scrape",
		},
		Posts:     campaign.Posts,
		Comments:  campaign.CombinedComments,
		Files:     written,
		HistoryID: historyID,
	}, nil
}

// ListHistory returns saved local scrape snapshots newest-first.
func (a *App) ListHistory() ([]history.Entry, error) {
	return a.store().ListEntries()
}

// LoadHistorySnapshot loads a previously saved post or campaign snapshot.
func (a *App) LoadHistorySnapshot(id string) (*history.Snapshot, error) {
	return a.store().LoadSnapshot(id)
}

// DeleteHistoryEntry deletes a snapshot from local history and any linked snapshot in the active workspace.
func (a *App) DeleteHistoryEntry(id string) error {
	if st, err := a.toolkitStore(); err == nil && st != nil {
		_ = st.DeleteSnapshotByLegacyHistoryID(a.currentWorkspaceID(), id)
	}
	return a.store().DeleteEntry(id)
}

// GetTriageState returns community triage tags and notes for a shortcode/campaign scope.
func (a *App) GetTriageState(scope string) (map[string]history.TriageItem, error) {
	return a.store().GetTriage(scope)
}

// SaveTriageItem saves or clears a community triage tag/note for a comment.
func (a *App) SaveTriageItem(scope, commentID, tag, note string) (map[string]history.TriageItem, error) {
	if st, err := a.toolkitStore(); err == nil && st != nil {
		_, _ = st.SaveTriage(a.currentWorkspaceID(), scope, commentID, tag, note)
	}
	return a.store().SaveTriageItem(scope, commentID, history.TriageItem{
		Tag:  tag,
		Note: note,
	})
}

// GetAIConfig returns the public AI provider configuration (never exposes raw API keys).
func (a *App) GetAIConfig() insights.PublicConfig {
	return a.aiStore().GetPublicConfig()
}

// SaveAIConfig persists AI provider preferences and stores API keys securely in OS Keychain.
func (a *App) SaveAIConfig(req insights.SaveConfigRequest) (insights.PublicConfig, error) {
	return a.aiStore().SaveConfig(req)
}

// DiscoverACPAgents scans the user's machine for installed ACP-compatible agents.
func (a *App) DiscoverACPAgents() []insights.ACPAgentInfo {
	return insights.DiscoverACPAgents()
}

// AttachACPAgent automatically finds (when agentID is "" or "auto") or selects an installed
// ACP agent, runs a live ACP initialize handshake, and saves it as the active AI provider
// so non-technical users can run AI Insights without configuring API keys.
func (a *App) AttachACPAgent(agentID string) (ACPAttachResult, error) {
	resolved, err := insights.ResolveACPAgent(agentID, "")
	if err != nil {
		return ACPAttachResult{}, err
	}
	verified, msg, err := insights.VerifyACPAgent(a.effectiveContext(), resolved)
	if err != nil {
		return ACPAttachResult{}, err
	}

	cur := a.aiStore().GetPublicConfig()
	modelLabel := verified.Name
	if verified.AgentName != "" {
		modelLabel = verified.AgentName
		if verified.AgentVersion != "" {
			modelLabel = fmt.Sprintf("%s (%s)", verified.AgentName, verified.AgentVersion)
		}
	}

	saved, err := a.aiStore().SaveConfig(insights.SaveConfigRequest{
		Provider:            insights.ProviderACP,
		Model:               modelLabel,
		ACPAgentID:          verified.ID,
		AnonymizeBeforeSend: cur.AnonymizeBeforeSend,
		MaxSubstantive:      cur.MaxSubstantive,
	})
	if err != nil {
		return ACPAttachResult{}, err
	}
	return ACPAttachResult{
		Config:  saved,
		Agent:   verified,
		Message: msg,
	}, nil
}

// TestAIConnection validates connectivity to ACP, Ollama, Gemini, OpenAI, or Anthropic.
func (a *App) TestAIConnection(req insights.SaveConfigRequest) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if provider == "" {
		provider = a.aiStore().GetPublicConfig().Provider
	}
	apiKey := a.aiStore().ResolveAPIKey(provider, req.APIKey)
	client, err := insights.NewProviderClient(insights.ProviderOptions{
		Provider:   provider,
		Model:      req.Model,
		BaseURL:    req.BaseURL,
		APIKey:     apiKey,
		ACPAgentID: req.ACPAgentID,
		ACPCommand: req.ACPCommand,
	})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(a.effectiveContext(), 20*time.Second)
	defer cancel()
	return client.TestConnection(ctx)
}

// RunAIInsights executes the 3-pass sentiment & ABSA pipeline via ACP, Ollama, or BYOK provider,
// strictly enforcing the active workspace's AI and privacy policy.
func (a *App) RunAIInsights(req AIInsightsRunRequest) (*insights.ReportBundle, error) {
	if len(req.Comments) == 0 {
		return nil, errors.New("collect comments first before running AI Insights")
	}
	client, eff, err := a.buildWorkspaceAIClient(false)
	if err != nil {
		return nil, err
	}

	runCtx, cancel := context.WithCancel(a.effectiveContext())
	a.mu.Lock()
	if a.insightsCancel != nil {
		a.insightsCancel()
	}
	a.insightsCancel = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.insightsCancel = nil
		a.mu.Unlock()
	}()

	meta := map[string]any{
		"post_url":      req.Metadata.PostURL,
		"shortcode":     req.Metadata.Shortcode,
		"scraped_count": len(req.Comments),
	}
	maxSub := req.MaxSubstantive
	if maxSub < 0 {
		maxSub = eff.MaxSubstantive
	}
	anonymize := req.AnonymizeBeforeSend || eff.AnonymizeBeforeSend

	return insights.Run(runCtx, client, insights.RunOptions{
		Comments:            req.Comments,
		SourceMetadata:      meta,
		BrandHandle:         req.BrandHandle,
		AnonymizeBeforeSend: anonymize,
		MaxSubstantive:      maxSub,
		OnProgress: func(ev insights.ProgressEvent) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "insights:progress", ev)
			}
		},
	})
}

// CancelAIInsights cancels an in-progress AI insights run.
func (a *App) CancelAIInsights() {
	a.mu.Lock()
	cancel := a.insightsCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// SelectAndImportInsights opens a native file picker to import summary_stats.json from ig-comment-insights.
func (a *App) SelectAndImportInsights() (*insights.ReportBundle, error) {
	if a.ctx == nil {
		return nil, errors.New("desktop window context unavailable")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import summary_stats.json (ig-comment-insights)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Insights Summary JSON (*.json)", Pattern: "*.json"},
		},
	})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	return insights.ImportReportFromSummaryFile(path)
}

// ImportInsightsFromPath imports an existing summary_stats.json by explicit path (also used by tests).
func (a *App) ImportInsightsFromPath(path string) (*insights.ReportBundle, error) {
	return insights.ImportReportFromSummaryFile(path)
}

// ExportInsightsReport exports summary_stats.json, insights_report.md, and enriched_comments.xlsx.
func (a *App) ExportInsightsReport(bundle insights.ReportBundle, comments []models.Comment, outputDir string) ([]string, error) {
	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = a.DefaultOutputDir()
	}
	code := "insights"
	if sc, ok := bundle.Summary.SourceMetadata["shortcode"].(string); ok && strings.TrimSpace(sc) != "" {
		code = sanitizeFilenamePart(sc)
	}
	targetDir := filepath.Join(dir, fmt.Sprintf("ig_%s_insights_%s", code, time.Now().Format("20060102_150405")))
	return insights.ExportBundle(&bundle, comments, targetDir)
}

// CancelScrape cancels any currently running scrape.
func (a *App) CancelScrape() {
	a.mu.Lock()
	cancel := a.scrapeCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// defaultCampaignName builds a distinguishable default label using shortcodes and scrape date.
func defaultCampaignName(postURLs []string, now time.Time) string {
	codes := make([]string, 0, len(postURLs))
	for _, raw := range postURLs {
		target, err := engine.ParseTarget(raw, models.PlatformAuto)
		if err == nil && target.ID != "" {
			codes = append(codes, target.ID)
		}
	}
	date := now.UTC().Format("2006-01-02")
	if len(codes) == 0 {
		return fmt.Sprintf("Campaign (%d posts) · %s UTC", len(postURLs), now.UTC().Format("2006-01-02 15:04:05"))
	}
	shown := codes
	suffix := ""
	if len(shown) > 3 {
		shown = shown[:3]
		suffix = fmt.Sprintf(" +%d", len(codes)-3)
	}
	return fmt.Sprintf("Campaign (%d posts: %s%s) · %s", len(codes), strings.Join(shown, ", "), suffix, date)
}

func sanitizeFilenamePart(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_-")
}

// ExportCurated exports a client-filtered or starred subset of comments with optional anonymization.
func (a *App) ExportCurated(req CuratedExportRequest) ([]string, error) {
	if len(req.Comments) == 0 {
		return nil, errors.New("no comments to export")
	}

	var formats []models.ExportFormat
	for _, f := range req.Formats {
		ef := models.ExportFormat(strings.ToLower(strings.TrimSpace(f)))
		if exporter.IsSupportedFormat(ef) {
			formats = append(formats, ef)
		}
	}
	if len(formats) == 0 {
		formats = []models.ExportFormat{models.FormatXLSX}
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = a.DefaultOutputDir()
	}

	code := sanitizeFilenamePart(req.Metadata.Shortcode)
	if code == "" {
		code = "comments"
	}
	suffix := sanitizeFilenamePart(req.Suffix)
	if suffix == "" {
		suffix = "filtered"
	}
	if req.Anonymize {
		suffix += "_anon"
	}

	res := &models.ScrapeResult{
		PostURL:            req.Metadata.PostURL,
		Shortcode:          req.Metadata.Shortcode,
		MediaID:            req.Metadata.MediaID,
		EngineUsed:         req.Metadata.EngineUsed,
		Comments:           req.Comments,
		TotalReportedCount: req.Metadata.TotalReportedCount,
		ElapsedSeconds:     req.Metadata.ElapsedSeconds,
		Warnings:           req.Metadata.Warnings,
	}

	timestamp := time.Now().Format("20060102_150405")
	basePath := filepath.Join(outputDir, fmt.Sprintf("ig_%s_%s_%s", code, suffix, timestamp))
	return exporter.ExportResultWithOptions(res, basePath, formats, exporter.ExportOptions{
		Anonymize:   req.Anonymize,
		FilterLabel: req.FilterLabel,
		TriageTags:  req.TriageTags,
	})
}

// SaveBase64File writes a client-generated artifact (e.g. quote card PNG or giveaway receipt TXT/JSON)
// safely inside the chosen output directory.
func (a *App) SaveBase64File(dir, filename, b64 string) (string, error) {
	outputDir := strings.TrimSpace(dir)
	if outputDir == "" {
		outputDir = a.DefaultOutputDir()
	}
	cleanName := filepath.Base(strings.TrimSpace(filename))
	if cleanName == "" || cleanName == "." || cleanName == ".." || strings.ContainsAny(cleanName, `/\`) {
		return "", errors.New("invalid filename")
	}

	// Strip optional data URI prefix (e.g. "data:image/png;base64,...")
	if idx := strings.Index(b64, ","); idx != -1 && strings.HasPrefix(b64[:idx], "data:") {
		b64 = b64[idx+1:]
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", fmt.Errorf("invalid base64 payload: %w", err)
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(outputDir, cleanName)
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return "", err
	}
	return target, nil
}

// OpenFullDiskAccessSettings opens macOS System Settings directly to
// Privacy & Security -> Full Disk Access so the user can grant browser-data access.
func (a *App) OpenFullDiskAccessSettings() error {
	if goruntime.GOOS != "darwin" {
		return errors.New("Full Disk Access settings are only available on macOS")
	}
	return exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles").Start()
}

// OpenExternalURL validates and opens an HTTP(S) URL in the user's default browser.
func (a *App) OpenExternalURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return errors.New("URL is empty")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return errors.New("invalid URL")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return errors.New("only http and https URLs are supported")
	}

	cleanURL := parsed.String()
	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, cleanURL)
		return nil
	}

	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", cleanURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", cleanURL)
	default:
		cmd = exec.Command("xdg-open", cleanURL)
	}
	return cmd.Start()
}

// OpenPath opens a file or directory using the OS default application (Finder/Explorer/xdg-open).
func (a *App) OpenPath(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("path is empty")
	}
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}
