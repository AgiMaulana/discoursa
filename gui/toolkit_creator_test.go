package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestCreatorModeEndToEndAllPhases(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.dbPath = filepath.Join(tmp, "creator-e2e.db")
	defer func() {
		if app.dbStore != nil {
			_ = app.dbStore.Close()
		}
	}()

	// Phase 1: Create & switch to Creator Mode workspace
	ws, err := app.SaveWorkspace(store.Workspace{
		Name:        "Agi Creator Studio",
		BrandHandle: "@agitech",
		ProfileMode: store.ProfileModeCreator,
	})
	if err != nil {
		t.Fatalf("SaveWorkspace: %v", err)
	}
	if _, err := app.SwitchWorkspace(ws.ID); err != nil {
		t.Fatalf("SwitchWorkspace: %v", err)
	}
	// Toggle mode roundtrip
	if toggled, err := app.SetActiveWorkspaceMode(store.ProfileModeBrand); err != nil || toggled.ProfileMode != store.ProfileModeBrand {
		t.Fatalf("toggle brand mode failed: %+v err=%v", toggled, err)
	}
	if toggled, err := app.SetActiveWorkspaceMode(store.ProfileModeCreator); err != nil || toggled.ProfileMode != store.ProfileModeCreator {
		t.Fatalf("toggle creator mode failed: %+v err=%v", toggled, err)
	}

	// Import 3 episodes of comments with superfans, replies, viewer requests, confusion, and debate
	epCSV := filepath.Join(tmp, "creator_comments.csv")
	_ = os.WriteFile(epCSV, []byte(
		"id,user_id,username,text,like_count,is_reply,created_at,post_shortcode\n"+
			"c1,u1,superfan,\"Part 2 please! Love this tutorial and camera lens breakdown!\",20,false,2026-12-24T14:00:00Z,EP1\n"+
			"c2,u9,agitech,\"Thanks! Dropping Part 2 on lighting next week!\",8,true,2026-12-24T14:15:00Z,EP1\n"+
			"c3,u2,retfan,\"A bit too fast in the middle, I got confused on the LUT step.\",12,false,2026-12-24T14:30:00Z,EP1\n"+
			"c4,u1,superfan,\"Back for episode 2! Super helpful explanation as always!\",15,false,2026-12-25T14:10:00Z,EP2\n"+
			"c5,u2,retfan,\"I disagree with the mic choice actually, overrated take.\",5,false,2026-12-25T14:20:00Z,EP2\n"+
			"c6,u1,superfan,\"Episode 3 delivered! Can you make a video on audio mixing?\",18,false,2026-12-26T14:05:00Z,EP3\n",
	), 0o600)
	if _, err := app.CommitCommentImport(epCSV, importer.CommentImportOptions{Label: "Creator Series"}); err != nil {
		t.Fatalf("CommitCommentImport: %v", err)
	}

	// Phase 2: Import creator Insights CSV (views, saves, shares, follows_gained)
	metricsCSV := filepath.Join(tmp, "insights.csv")
	_ = os.WriteFile(metricsCSV, []byte(
		"post_shortcode,metric_name,value\n"+
			"EP1,views,15000\n"+
			"EP1,saves,750\n"+
			"EP1,shares,210\n"+
			"EP1,follows_gained,120\n"+
			"EP1,avg_watch_pct,74.5\n",
	), 0o600)
	if _, err := app.CommitBusinessMetricsImport(metricsCSV, importer.BusinessMetricImportOptions{}); err != nil {
		t.Fatalf("CommitBusinessMetricsImport: %v", err)
	}

	dash, err := app.GetCommandDashboard()
	if err != nil {
		t.Fatalf("GetCommandDashboard: %v", err)
	}
	if dash.ProfileMode != store.ProfileModeCreator || dash.CreatorSummary == nil {
		t.Fatalf("expected creator dashboard, got mode=%s summary=%+v", dash.ProfileMode, dash.CreatorSummary)
	}
	if dash.CreatorSummary.Engagement.Insights.TotalSaves != 750 {
		t.Fatalf("expected 750 saves in creator dashboard, got %+v", dash.CreatorSummary.Engagement.Insights)
	}

	eng, err := app.GetCreatorEngagementReport(nil, "")
	if err != nil {
		t.Fatalf("GetCreatorEngagementReport: %v", err)
	}
	if eng.ConversationDepthScore <= 0 || len(eng.PeakActivityHours) == 0 || eng.PeakActivityHours[0].HourUTC != 14 {
		t.Fatalf("unexpected creator engagement report: %+v", eng)
	}

	// Phase 3: Creator Lab scoring & Creator Intelligence Lens
	lab, err := app.RunCreativePerformanceLab(nil, "")
	if err != nil {
		t.Fatalf("RunCreativePerformanceLab: %v", err)
	}
	if lab.ScoringMode != store.ProfileModeCreator {
		t.Fatalf("expected creator scoring mode in Creative Lab, got %q", lab.ScoringMode)
	}

	intel, err := app.RunCreatorIntelligence(nil)
	if err != nil {
		t.Fatalf("RunCreatorIntelligence: %v", err)
	}
	if len(intel.ViewerRequests) == 0 || len(intel.ConfusionSignals) == 0 || len(intel.DebateRadar) == 0 {
		t.Fatalf("expected populated creator intelligence lenses, got %+v", intel)
	}

	// Phase 4: Superfan Tiers, Series Retention, and Creator Media Kit export
	sf, err := app.GetSuperfanReport(nil)
	if err != nil {
		t.Fatalf("GetSuperfanReport: %v", err)
	}
	if sf.CoreSuperfanCount != 1 || sf.ReturningCount != 1 {
		t.Fatalf("expected 1 core superfan and 1 returning fan, got %+v", sf)
	}
	if len(sf.SeriesRetention) != 2 {
		t.Fatalf("expected 2 series retention transitions, got %+v", sf.SeriesRetention)
	}

	preview, err := app.BuildReportPreview(BuildReportRequest{
		ReportType: "creator_media_kit",
		Anonymize:  true,
	})
	if err != nil {
		t.Fatalf("BuildReportPreview(creator_media_kit): %v", err)
	}
	if preview.ReportType != "creator_media_kit" || len(preview.KPIs) != 4 {
		t.Fatalf("unexpected media kit preview: %+v", preview)
	}

	outDir := filepath.Join(tmp, "media-kit-out")
	expResp, err := app.SaveAndExportReport(SaveExportReportRequest{
		Report:    preview,
		Formats:   []string{"pdf", "pptx", "xlsx", "csv"},
		OutputDir: outDir,
	})
	if err != nil {
		t.Fatalf("SaveAndExportReport: %v", err)
	}
	if len(expResp.Manifest.Files) != 4 {
		t.Fatalf("expected 4 exported media kit files, got %+v", expResp.Manifest.Files)
	}
}
