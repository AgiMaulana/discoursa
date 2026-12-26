package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/engine/xsource"
	"github.com/AgiMaulana/discoursa/internal/history"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
)

func TestValidatePostURL(t *testing.T) {
	app := NewApp()

	ok := app.ValidatePostURL("https://www.instagram.com/reel/CBHH2KjI6BW/")
	if !ok.Valid || ok.Platform != "instagram" || ok.Shortcode != "CBHH2KjI6BW" {
		t.Fatalf("expected valid Instagram URL, got %+v", ok)
	}

	th := app.ValidatePostURL("https://www.threads.com/@agimaulana.xyz/post/DhXc7tbEfZ6")
	if !th.Valid || th.Platform != "threads" || th.Shortcode != "DhXc7tbEfZ6" {
		t.Fatalf("expected valid Threads URL, got %+v", th)
	}

	thBare := app.ValidatePostURLForPlatform("DhXc7tbEfZ6", "threads")
	if !thBare.Valid || thBare.Platform != "threads" || thBare.Shortcode != "DhXc7tbEfZ6" {
		t.Fatalf("expected valid bare Threads code with explicit platform, got %+v", thBare)
	}

	yt := app.ValidatePostURL("https://www.youtube.com/watch?v=dQw4w9WgXcQ")
	if !yt.Valid || yt.Platform != "youtube" || yt.Shortcode != "dQw4w9WgXcQ" {
		t.Fatalf("expected valid YouTube URL, got %+v", yt)
	}

	x := app.ValidatePostURL("https://x.com/golang/status/1845678901234567890")
	if !x.Valid || x.Platform != "x" || x.Shortcode != "1845678901234567890" {
		t.Fatalf("expected valid X URL, got %+v", x)
	}

	tt := app.ValidatePostURL("https://www.tiktok.com/@tiktok/video/7106594312292453675")
	if !tt.Valid || tt.Platform != "tiktok" || tt.Shortcode != "7106594312292453675" {
		t.Fatalf("expected valid TikTok URL, got %+v", tt)
	}

	bad := app.ValidatePostURL("https://example.com/nope")
	if bad.Valid || bad.Error == "" {
		t.Fatalf("expected invalid URL error, got %+v", bad)
	}
}

func TestSessionLifecycleInApp(t *testing.T) {
	app := NewApp()
	app.sessionPath = filepath.Join(t.TempDir(), "session.json")

	st := app.GetSessionStatus(false)
	if st.Authenticated {
		t.Fatalf("expected unauthenticated initially")
	}

	if _, err := app.SaveManualSession("", ""); err == nil {
		t.Fatalf("expected error for empty sessionid")
	}

	saved, err := app.SaveManualSession("test_session_id", "test_csrf")
	if err != nil {
		t.Fatalf("SaveManualSession error: %v", err)
	}
	if !saved.Authenticated || !saved.HasCSRF {
		t.Errorf("expected authenticated session with CSRF, got %+v", saved)
	}

	if err := session.SaveMetadata(app.sessionPath, "demo_account", "777"); err != nil {
		t.Fatalf("SaveMetadata error: %v", err)
	}
	cached := app.GetSessionStatus(false)
	if cached.Username != "demo_account" || cached.UserID != "777" {
		t.Errorf("expected cached username demo_account and user_id 777, got %+v", cached)
	}

	if err := app.Logout(); err != nil {
		t.Fatalf("Logout error: %v", err)
	}

	after := app.GetSessionStatus(false)
	if after.Authenticated || after.Username != "" {
		t.Errorf("expected unauthenticated with empty username after logout, got %+v", after)
	}
}

func TestBrowserProfileAndResetLoginState(t *testing.T) {
	tmp := t.TempDir()
	profileDir := filepath.Join(tmp, "browser-profile")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		t.Fatalf("mkdir profile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(profileDir, "Preferences"), []byte("{}"), 0o600); err != nil {
		t.Fatalf("write profile marker: %v", err)
	}

	app := NewApp()
	app.sessionPath = filepath.Join(tmp, "session.json")
	app.browserProfileDir = profileDir

	saved, err := app.SaveManualSession("test_session_id", "test_csrf")
	if err != nil {
		t.Fatalf("SaveManualSession error: %v", err)
	}
	if !saved.Authenticated || !saved.HasBrowserProfile {
		t.Fatalf("expected authenticated + browser profile present, got %+v", saved)
	}

	// Logout clears saved session but preserves persistent browser profile.
	if err := app.Logout(); err != nil {
		t.Fatalf("Logout error: %v", err)
	}
	afterLogout := app.GetSessionStatus(false)
	if afterLogout.Authenticated {
		t.Errorf("expected unauthenticated after logout")
	}
	if !afterLogout.HasBrowserProfile {
		t.Errorf("expected persistent browser profile to remain after logout")
	}

	// Re-save session and verify ResetLoginState wipes both.
	if _, err := app.SaveManualSession("test_session_id", "test_csrf"); err != nil {
		t.Fatalf("re-save session: %v", err)
	}
	afterReset, err := app.ResetLoginState()
	if err != nil {
		t.Fatalf("ResetLoginState error: %v", err)
	}
	if afterReset.Authenticated {
		t.Errorf("expected unauthenticated after ResetLoginState")
	}
	if afterReset.HasBrowserProfile {
		t.Errorf("expected browser profile cleared after ResetLoginState")
	}
}

func TestXSessionLifecycleInApp(t *testing.T) {
	tmp := t.TempDir()
	profileDir := filepath.Join(tmp, "x-browser-profile")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		t.Fatalf("mkdir profile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(profileDir, "Preferences"), []byte("{}"), 0o600); err != nil {
		t.Fatalf("write profile marker: %v", err)
	}

	app := NewApp()
	app.xSessionPath = filepath.Join(tmp, "x_session.json")
	app.xBrowserProfileDir = profileDir

	st := app.GetXSessionStatus(false)
	if st.Authenticated {
		t.Fatalf("expected unauthenticated X session initially")
	}
	if !st.HasBrowserProfile {
		t.Fatalf("expected X browser profile detected")
	}

	if _, err := app.SaveManualXSession("only_auth", ""); err == nil {
		t.Fatalf("expected error when ct0 is missing")
	}

	saved, err := app.SaveManualXSession("test_auth_token", "test_ct0")
	if err != nil {
		t.Fatalf("SaveManualXSession error: %v", err)
	}
	if !saved.Authenticated || !saved.HasCSRF {
		t.Fatalf("expected authenticated X session with ct0, got %+v", saved)
	}

	if err := xsource.SaveSessionMetadata(app.xSessionPath, "x_demo_user", "12345"); err != nil {
		t.Fatalf("SaveSessionMetadata error: %v", err)
	}
	cached := app.GetXSessionStatus(false)
	if cached.Username != "x_demo_user" {
		t.Errorf("expected cached X username x_demo_user, got %+v", cached)
	}

	// LogoutX clears saved session file but preserves persistent X browser profile.
	if err := app.LogoutX(); err != nil {
		t.Fatalf("LogoutX error: %v", err)
	}
	afterLogout := app.GetXSessionStatus(false)
	if afterLogout.Authenticated || !afterLogout.HasBrowserProfile {
		t.Errorf("expected unauthenticated with preserved profile after LogoutX, got %+v", afterLogout)
	}

	// Re-save and verify ResetXLoginState wipes both.
	if _, err := app.SaveManualXSession("test_auth_token", "test_ct0"); err != nil {
		t.Fatalf("re-save X session: %v", err)
	}
	afterReset, err := app.ResetXLoginState()
	if err != nil {
		t.Fatalf("ResetXLoginState error: %v", err)
	}
	if afterReset.Authenticated || afterReset.HasBrowserProfile {
		t.Errorf("expected both X session and profile cleared after ResetXLoginState, got %+v", afterReset)
	}
}

func TestGetAppInfoAndVersionNormalization(t *testing.T) {
	origVer, origCommit, origDate := version, commit, date
	t.Cleanup(func() {
		version, commit, date = origVer, origCommit, origDate
	})

	version = "v1.2.3"
	commit = "abcdef1234567890"
	date = "2026-12-20T00:00:00Z"

	app := NewApp()
	info := app.GetAppInfo()
	if info.Version != "v1.2.3" {
		t.Fatalf("expected version v1.2.3, got %q", info.Version)
	}
	if info.Commit != "abcdef1" {
		t.Fatalf("expected short commit abcdef1, got %q", info.Commit)
	}
	if info.BuildDate != "2026-12-20T00:00:00Z" {
		t.Fatalf("expected build date preserved, got %q", info.BuildDate)
	}
	if !info.IsFree || info.License != AppLicense {
		t.Fatalf("expected free MIT metadata, got %+v", info)
	}
	if info.RepoURL != "https://github.com/AgiMaulana/discoursa/" {
		t.Fatalf("unexpected RepoURL: %q", info.RepoURL)
	}
	if info.AppreciateURL != "https://agimaulana.cv/appreciate/" {
		t.Fatalf("unexpected AppreciateURL: %q", info.AppreciateURL)
	}

	if got := normalizeVersionLabel("3.0.0-dev"); got != "v3.0.0-dev" {
		t.Fatalf("expected v3.0.0-dev, got %q", got)
	}
	if got := normalizeVersionLabel(""); got != "v"+DefaultSemver {
		t.Fatalf("expected fallback v%s, got %q", DefaultSemver, got)
	}
}

func TestOpenExternalURLValidation(t *testing.T) {
	app := NewApp()
	badInputs := []string{
		"",
		"   ",
		"javascript:alert(1)",
		"file:///etc/passwd",
		"ftp://example.com/file",
		"https://",
	}
	for _, raw := range badInputs {
		if err := app.OpenExternalURL(raw); err == nil {
			t.Errorf("expected OpenExternalURL(%q) to fail validation", raw)
		}
	}
}

func TestBuildAppMenuPlatforms(t *testing.T) {
	app := NewApp()

	macMenu := buildAppMenu(app, "darwin")
	if len(macMenu.Items) != 4 {
		t.Fatalf("expected 4 top-level menus on darwin (App, Edit, Window, Help), got %d", len(macMenu.Items))
	}
	if macMenu.Items[0].Label != AppName {
		t.Errorf("expected darwin first menu %q, got %q", AppName, macMenu.Items[0].Label)
	}
	if macMenu.Items[3].Label != "Help" {
		t.Errorf("expected darwin fourth menu Help, got %q", macMenu.Items[3].Label)
	}

	winMenu := buildAppMenu(app, "windows")
	for _, item := range winMenu.Items {
		if item.Label == "" {
			t.Fatalf("windows menu must not include Mac-only blank role items: %+v", item)
		}
	}
	if len(winMenu.Items) != 2 || winMenu.Items[0].Label != "File" || winMenu.Items[1].Label != "Help" {
		t.Fatalf("unexpected windows top-level menus: %+v", winMenu.Items)
	}
}

func TestExportCuratedAndSaveBase64File(t *testing.T) {
	app := NewApp()
	dir := t.TempDir()

	files, err := app.ExportCurated(CuratedExportRequest{
		Comments: []models.Comment{
			{ID: "1", Username: "real_user", Text: "How much is this?", LikeCount: 5},
		},
		Metadata:    models.Metadata{Shortcode: "ABC123", PostURL: "https://www.instagram.com/p/ABC123/"},
		Formats:     []string{"csv", "xlsx"},
		OutputDir:   dir,
		Suffix:      "leads",
		FilterLabel: "Buying Intent",
		Anonymize:   true,
	})
	if err != nil {
		t.Fatalf("ExportCurated error: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
	if !strings.Contains(filepath.Base(files[0]), "leads_anon") {
		t.Errorf("expected anonymized suffix in filename, got %s", files[0])
	}

	payload := "data:text/plain;base64," + base64.StdEncoding.EncodeToString([]byte("receipt-ok"))
	saved, err := app.SaveBase64File(dir, "../receipt.txt", payload)
	if err != nil {
		t.Fatalf("SaveBase64File error: %v", err)
	}
	if filepath.Dir(saved) != dir || filepath.Base(saved) != "receipt.txt" {
		t.Fatalf("path traversal guard failed: saved at %s", saved)
	}
	raw, err := os.ReadFile(saved)
	if err != nil || string(raw) != "receipt-ok" {
		t.Fatalf("unexpected file contents: %q err=%v", string(raw), err)
	}
}

func TestBatchValidationHistoryAndTriageInApp(t *testing.T) {
	app := NewApp()
	app.historyStore = history.NewStore(t.TempDir())

	val := app.ValidateBatchURLs("https://www.instagram.com/p/CBHH2KjI6BW/\nhttps://www.instagram.com/reel/Dfb3RVOJ7A7/\nhttps://example.com/nope\nCBHH2KjI6BW")
	if val.ValidCount != 2 || val.InvalidCount != 1 || len(val.Shortcodes) != 2 {
		t.Fatalf("unexpected ValidateBatchURLs result: %+v", val)
	}

	entry, err := app.store().SavePostSnapshot(&models.ScrapeResult{
		Shortcode: "CBHH2KjI6BW",
		Comments:  []models.Comment{{ID: "1", Username: "u1", Text: "Great!"}},
	}, nil)
	if err != nil {
		t.Fatalf("SavePostSnapshot error: %v", err)
	}

	entries, err := app.ListHistory()
	if err != nil || len(entries) != 1 || entries[0].ID != entry.ID {
		t.Fatalf("ListHistory mismatch: %+v err=%v", entries, err)
	}

	snap, err := app.LoadHistorySnapshot(entry.ID)
	if err != nil || len(snap.Comments) != 1 {
		t.Fatalf("LoadHistorySnapshot mismatch: %+v err=%v", snap, err)
	}

	triage, err := app.SaveTriageItem("CBHH2KjI6BW", "1", "lead", "DM sent")
	if err != nil || triage["1"].Tag != "lead" {
		t.Fatalf("SaveTriageItem failed: %+v err=%v", triage, err)
	}
	loadedTriage, err := app.GetTriageState("CBHH2KjI6BW")
	if err != nil || loadedTriage["1"].Note != "DM sent" {
		t.Fatalf("GetTriageState failed: %+v err=%v", loadedTriage, err)
	}

	if err := app.DeleteHistoryEntry(entry.ID); err != nil {
		t.Fatalf("DeleteHistoryEntry error: %v", err)
	}
	after, _ := app.ListHistory()
	if len(after) != 0 {
		t.Fatalf("expected 0 entries after delete, got %d", len(after))
	}
}

func TestAIConfigAndInsightsImportExportInApp(t *testing.T) {
	app := NewApp()
	app.aiConfigStore = insights.NewFileOnlyConfigStore(t.TempDir())

	cfg, err := app.SaveAIConfig(insights.SaveConfigRequest{
		Provider:            insights.ProviderOpenAI,
		Model:               "gpt-4o-mini",
		APIKey:              "sk-test-secret",
		AnonymizeBeforeSend: true,
		MaxSubstantive:      200,
	})
	if err != nil {
		t.Fatalf("SaveAIConfig error: %v", err)
	}
	if !cfg.HasKey || cfg.Provider != insights.ProviderOpenAI || cfg.MaxSubstantive != 200 {
		t.Fatalf("unexpected AI config: %+v", cfg)
	}

	got := app.GetAIConfig()
	if !got.HasKey || got.Model != "gpt-4o-mini" {
		t.Fatalf("GetAIConfig mismatch: %+v", got)
	}

	// Test ExportInsightsReport + ImportInsightsFromPath round-trip
	bundle := insights.ReportBundle{
		Summary: insights.SummaryStats{
			SourceMetadata: map[string]any{"shortcode": "DEMO_AI"},
			Dataset:        insights.DatasetStats{TotalComments: 1, AnalyzedCount: 1, TotalLikeWeight: 11},
			PolarityBreakdown: []insights.PolarityStat{
				{Polarity: "positive", Count: 1, VolumePct: 100, WeightedScore: 11, WeightedPct: 100},
			},
		},
		Annotations: map[string]insights.Annotation{
			"1": {ID: "1", Polarity: "positive", Emotion: "loved", Aspects: []string{"Quality"}, Driver: "Great product"},
		},
		Provider: "openai",
		Model:    "gpt-4o-mini",
	}
	outDir := t.TempDir()
	files, err := app.ExportInsightsReport(bundle, []models.Comment{{ID: "1", Username: "u1", Text: "Love it!", LikeCount: 10}}, outDir)
	if err != nil || len(files) != 3 {
		t.Fatalf("ExportInsightsReport failed: files=%v err=%v", files, err)
	}

	imported, err := app.ImportInsightsFromPath(files[0])
	if err != nil || imported.Summary.Dataset.TotalLikeWeight != 11 {
		t.Fatalf("ImportInsightsFromPath failed: %+v err=%v", imported, err)
	}

	// Verify DiscoverACPAgents returns known registry and saving ACP config works without API key
	agents := app.DiscoverACPAgents()
	if len(agents) < 5 {
		t.Fatalf("expected DiscoverACPAgents registry, got %d", len(agents))
	}
	acpCfg, err := app.SaveAIConfig(insights.SaveConfigRequest{
		Provider:            insights.ProviderACP,
		Model:               "Antigravity",
		ACPAgentID:          "agy",
		AnonymizeBeforeSend: true,
		MaxSubstantive:      300,
	})
	if err != nil || acpCfg.Provider != insights.ProviderACP || !acpCfg.HasKey || acpCfg.ACPAgentID != "agy" {
		t.Fatalf("SaveAIConfig ACP failed: %+v err=%v", acpCfg, err)
	}
}
