package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func importerOpts(label string) importer.CommentImportOptions {
	return importer.CommentImportOptions{Label: label}
}

func TestToolkitV31ImportAndAudienceInApp(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.dbPath = filepath.Join(tmp, "toolkit.db")
	t.Cleanup(func() {
		if app.dbStore != nil {
			_ = app.dbStore.Close()
		}
	})

	csvA := filepath.Join(tmp, "creator_a.csv")
	_ = os.WriteFile(csvA, []byte("id,user_id,username,text,like_count,post_shortcode\n"+
		"a1,1,u1,Love this serum!,10,POST_A\n"+
		"a2,2,u2,How much is it?,5,POST_A\n"+
		"a3,3,u3,Amazing results!,4,POST_A\n"), 0o600)

	csvB := filepath.Join(tmp, "creator_b.csv")
	_ = os.WriteFile(csvB, []byte("id,user_id,username,text,like_count,post_shortcode\n"+
		"b1,2,u2,Price please?,6,POST_B\n"+
		"b2,3,u3,Recommended banget!,9,POST_B\n"+
		"b3,4,u4,Where to buy?,2,POST_B\n"+
		"b4,5,u5,Nice reel,1,POST_B\n"), 0o600)

	resA, err := app.CommitCommentImport(csvA, importerOpts("Creator A"))
	if err != nil || resA.Snapshot == nil {
		t.Fatalf("CommitCommentImport A failed: %v", err)
	}
	resB, err := app.CommitCommentImport(csvB, importerOpts("Creator B"))
	if err != nil || resB.Snapshot == nil {
		t.Fatalf("CommitCommentImport B failed: %v", err)
	}

	aud, err := app.AnalyzeAudience(AudienceAnalysisRequest{
		CurrentSnapshotIDs: []string{resA.Snapshot.ID, resB.Snapshot.ID},
		MinAdvPosts:        2,
		MinAdvComments:     2,
	})
	if err != nil {
		t.Fatalf("AnalyzeAudience failed: %v", err)
	}
	if len(aud.Overlap.Pairs) != 1 || aud.Overlap.Pairs[0].SharedCount != 2 || aud.Overlap.Pairs[0].UnionCount != 5 || aud.Overlap.Pairs[0].JaccardPct != 40.0 {
		t.Fatalf("unexpected overlap result: %+v", aud.Overlap)
	}
	if len(aud.Advocates) != 1 || aud.Advocates[0].UserID != "3" {
		t.Fatalf("expected user 3 as advocate across 2 posts, got %+v", aud.Advocates)
	}

	outPath, err := app.ExportAudienceAnalysis(AudienceAnalysisRequest{
		CurrentSnapshotIDs: []string{resA.Snapshot.ID, resB.Snapshot.ID},
	}, tmp, "xlsx")
	if err != nil {
		t.Fatalf("ExportAudienceAnalysis failed: %v", err)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected exported audience xlsx on disk: %v", err)
	}
}

func TestToolkitV32ToV35EndToEndInApp(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.dbPath = filepath.Join(tmp, "toolkit.db")
	app.aiConfigStore = insights.NewFileOnlyConfigStore(tmp)
	t.Cleanup(func() {
		if app.dbStore != nil {
			_ = app.dbStore.Close()
		}
	})

	// 1. Client workspace creation, switching, and strict local-only AI policy
	ws, err := app.SaveWorkspace(store.Workspace{Name: "Acme Skincare", BrandHandle: "@acmeskin"})
	if err != nil {
		t.Fatalf("SaveWorkspace failed: %v", err)
	}
	if _, err := app.SwitchWorkspace(ws.ID); err != nil {
		t.Fatalf("SwitchWorkspace failed: %v", err)
	}
	polView, err := app.SaveWorkspaceAIPolicy(store.WorkspaceAIPolicy{
		InheritGlobal:       false,
		Provider:            insights.ProviderOpenAI,
		LocalOnly:           true,
		AnonymizeBeforeSend: true,
		AllowBackgroundAI:   false,
	})
	if err != nil || !polView.Effective.LocalOnly {
		t.Fatalf("SaveWorkspaceAIPolicy failed: %+v err=%v", polView, err)
	}

	// 2. Import comments + business metric into client workspace
	csvPath := filepath.Join(tmp, "acme.csv")
	_ = os.WriteFile(csvPath, []byte("id,user_id,username,text,like_count,post_shortcode\n"+
		"c1,10,buyer_ina,Harga berapa kak? Mau beli!,12,ACME1\n"+
		"c2,20,fan_siti,Love this serum banget!,8,ACME1\n"), 0o600)
	imp, err := app.CommitCommentImport(csvPath, importer.CommentImportOptions{Label: "KOL Nadia", CreatorLabel: "@nadia"})
	if err != nil || imp.Snapshot == nil {
		t.Fatalf("CommitCommentImport failed: %v", err)
	}
	if _, err := app.SaveBusinessMetric(store.BusinessMetric{
		CreatorLabel: "@nadia",
		MetricName:   "collaboration_fee",
		Value:        500000,
		Currency:     "IDR",
	}); err != nil {
		t.Fatalf("SaveBusinessMetric failed: %v", err)
	}

	// 3. Content opportunities, deterministic draft, leads & library
	opps, err := app.ListContentOpportunities([]string{imp.Snapshot.ID}, "", true)
	if err != nil || len(opps) == 0 {
		t.Fatalf("ListContentOpportunities failed: %+v err=%v", opps, err)
	}
	draft, err := app.GenerateContentDraft(GenerateDraftInput{
		SnapshotIDs:  []string{imp.Snapshot.ID},
		ArtifactType: "reel_script",
		TopicTitle:   opps[0].Title,
		UseAI:        false,
	})
	if err != nil || draft.Version != 1 {
		t.Fatalf("GenerateContentDraft failed: %+v err=%v", draft, err)
	}
	leads, err := app.SyncLeadsFromSnapshots([]string{imp.Snapshot.ID}, "@acmeskin")
	if err != nil || len(leads) != 1 {
		t.Fatalf("SyncLeadsFromSnapshots failed: %+v err=%v", leads, err)
	}

	// 4. Campaigns strategy & KOL cost efficiency
	strat, err := app.EvaluateCampaignStrategy(CampaignEvalRequest{SnapshotIDs: []string{imp.Snapshot.ID}})
	if err != nil || len(strat.Groups) != 1 || strat.Groups[0].Cost.CostPerIntentComment == nil || *strat.Groups[0].Cost.CostPerIntentComment != 500000 {
		t.Fatalf("EvaluateCampaignStrategy mismatch: %+v err=%v", strat, err)
	}

	// 5. Unified Report Builder + Frozen Re-export (PDF, PPTX, XLSX)
	repPreview, err := app.BuildReportPreview(BuildReportRequest{
		ReportType:  "campaign_recap",
		Title:       "Acme Q4 Report",
		SnapshotIDs: []string{imp.Snapshot.ID},
		Anonymize:   true,
	})
	if err != nil || repPreview.Title != "Acme Q4 Report" {
		t.Fatalf("BuildReportPreview failed: %+v err=%v", repPreview, err)
	}
	exportDir := filepath.Join(tmp, "reports")
	savedRep, err := app.SaveAndExportReport(SaveExportReportRequest{
		Report:    repPreview,
		Formats:   []string{"pdf", "pptx", "xlsx"},
		OutputDir: exportDir,
	})
	if err != nil || savedRep.SavedReport == nil || len(savedRep.Manifest.Files) != 3 {
		t.Fatalf("SaveAndExportReport failed: %+v err=%v", savedRep, err)
	}
	reexp, err := app.ReexportSavedReport(savedRep.SavedReport.ID, []string{"pdf"}, exportDir)
	if err != nil || reexp.Files["pdf"] == "" {
		t.Fatalf("ReexportSavedReport failed: %+v err=%v", reexp, err)
	}

	// 6. Listening watch rule CRUD & Workspace backup export
	watch, err := app.SaveWatchRule(store.WatchRule{
		Name:             "Acme Watch",
		TargetShortcodes: []string{"https://www.instagram.com/reel/ACME1/"},
		IntervalMinutes:  30,
		Enabled:          true,
	})
	if err != nil || len(watch.TargetShortcodes) != 1 || watch.TargetShortcodes[0] != "ACME1" {
		t.Fatalf("SaveWatchRule failed: %+v err=%v", watch, err)
	}
	backupPath, err := app.ExportWorkspaceBackup(tmp)
	if err != nil {
		t.Fatalf("ExportWorkspaceBackup failed: %v", err)
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}
}
