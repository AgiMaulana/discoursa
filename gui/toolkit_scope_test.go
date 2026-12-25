package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/scope"
)

func TestToolkitExplicitDataScopeEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.dbPath = filepath.Join(tmp, "scope.db")
	app.aiConfigStore = insights.NewFileOnlyConfigStore(tmp)
	t.Cleanup(func() {
		if app.dbStore != nil {
			_ = app.dbStore.Close()
		}
	})

	csvA := filepath.Join(tmp, "a.csv")
	_ = os.WriteFile(csvA, []byte("id,user_id,username,text,like_count,post_shortcode\n"+
		"a1,1,u1,Love this serum!,10,POST_A\n"+
		"a2,2,u2,Where to buy?,5,POST_A\n"), 0o600)
	csvB := filepath.Join(tmp, "b.csv")
	_ = os.WriteFile(csvB, []byte("id,user_id,username,text,like_count,post_shortcode\n"+
		"b1,3,u3,Price please?,6,POST_B\n"+
		"b2,4,u4,Recommended banget!,9,POST_B\n"+
		"b3,5,u5,Nice reel,1,POST_B\n"), 0o600)

	resA, err := app.CommitCommentImport(csvA, importer.CommentImportOptions{Label: "Creator A"})
	if err != nil || resA.Snapshot == nil {
		t.Fatalf("import A: %v", err)
	}
	resB, err := app.CommitCommentImport(csvB, importer.CommentImportOptions{Label: "Creator B"})
	if err != nil || resB.Snapshot == nil {
		t.Fatalf("import B: %v", err)
	}

	// Workspace-wide fallback must be flagged non-explicit and report all snapshots/comments.
	wide, err := app.GetDataScope(DataScopeRequest{})
	if err != nil {
		t.Fatalf("GetDataScope wide: %v", err)
	}
	if wide.Kind != scope.KindWorkspace || wide.Explicit || wide.SnapshotCount != 2 || wide.CommentCount != 5 || wide.PostCount != 2 {
		t.Fatalf("unexpected wide scope: %+v", wide)
	}

	selected, err := app.GetDataScope(DataScopeRequest{SnapshotIDs: []string{resA.Snapshot.ID}})
	if err != nil {
		t.Fatalf("GetDataScope selected: %v", err)
	}
	if selected.Kind != scope.KindSnapshots || !selected.Explicit || selected.SnapshotCount != 1 || selected.CommentCount != 2 || selected.PostCount != 1 {
		t.Fatalf("unexpected selected scope: %+v", selected)
	}

	mi, err := app.RunMarketingIntelligence(MarketingIntelligenceRequest{SnapshotIDs: []string{resA.Snapshot.ID}})
	if err != nil || mi.Scope == nil || mi.Scope.Explicit != true || mi.Scope.CommentCount != 2 {
		t.Fatalf("RunMarketingIntelligence scope mismatch: %+v err=%v", mi.Scope, err)
	}
	trends, err := app.RunTrendRadar([]string{resB.Snapshot.ID})
	if err != nil || trends.Scope == nil || trends.Scope.CommentCount != 3 {
		t.Fatalf("RunTrendRadar scope mismatch: %+v err=%v", trends.Scope, err)
	}
	brief, err := app.GenerateDailyMarketingBrief([]string{resA.Snapshot.ID})
	if err != nil || brief.Scope == nil || brief.Scope.Explicit != true {
		t.Fatalf("GenerateDailyMarketingBrief scope mismatch: %+v err=%v", brief.Scope, err)
	}
	syncRes, err := app.SyncCommunityInbox([]string{resB.Snapshot.ID}, "")
	if err != nil || syncRes.Scope == nil || syncRes.Scope.CommentCount != 3 {
		t.Fatalf("SyncCommunityInbox scope mismatch: %+v err=%v", syncRes.Scope, err)
	}
	strat, err := app.EvaluateCampaignStrategy(CampaignEvalRequest{SnapshotIDs: []string{resA.Snapshot.ID}})
	if err != nil || strat.Scope == nil || strat.Scope.Explicit != true || strat.Scope.SnapshotCount != 1 {
		t.Fatalf("EvaluateCampaignStrategy scope mismatch: %+v err=%v", strat.Scope, err)
	}
	aud, err := app.AnalyzeAudience(AudienceAnalysisRequest{CurrentSnapshotIDs: []string{resA.Snapshot.ID}})
	if err != nil || aud.Scope == nil || aud.Scope.CommentCount != 2 {
		t.Fatalf("AnalyzeAudience scope mismatch: %+v err=%v", aud.Scope, err)
	}
	rep, err := app.BuildReportPreview(BuildReportRequest{SnapshotIDs: []string{resA.Snapshot.ID}})
	if err != nil || rep.Scope == nil || rep.Scope.CommentCount != 2 {
		t.Fatalf("BuildReportPreview scope mismatch: %+v err=%v", rep.Scope, err)
	}
	if len(rep.CoverageMethodology) == 0 || !strings.HasPrefix(rep.CoverageMethodology[0], "Scope: ") {
		t.Fatalf("report methodology missing explicit scope line: %+v", rep.CoverageMethodology)
	}

	wideRep, err := app.BuildReportPreview(BuildReportRequest{})
	if err != nil || wideRep.Scope == nil || wideRep.Scope.Explicit || wideRep.Scope.SnapshotCount != 2 || wideRep.Scope.CommentCount != 5 {
		t.Fatalf("workspace-wide report scope mismatch: %+v err=%v", wideRep.Scope, err)
	}
}
