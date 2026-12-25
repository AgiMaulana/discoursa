package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/scope"
)

func TestAudienceOverlapFlagsAndDeduplicates(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.dbPath = filepath.Join(tmp, "overlap.db")
	app.aiConfigStore = insights.NewFileOnlyConfigStore(tmp)
	t.Cleanup(func() {
		if app.dbStore != nil {
			_ = app.dbStore.Close()
		}
	})

	csv := filepath.Join(tmp, "nike.csv")
	_ = os.WriteFile(csv, []byte("id,user_id,username,text,like_count,post_shortcode\n"+
		"n1,1,u1,Love this!,10,NIKE1\n"+
		"n2,2,u2,How much?,5,NIKE1\n"+
		"n3,3,u3,Amazing!,4,NIKE1\n"), 0o600)
	resA, err := app.CommitCommentImport(csv, importer.CommentImportOptions{Label: "Nike Import"})
	if err != nil || resA.Snapshot == nil {
		t.Fatalf("import A: %v", err)
	}
	// Same comments (different row order/content hash), same post -> identical duplicate snapshot.
	csvB := filepath.Join(tmp, "legacy.csv")
	_ = os.WriteFile(csvB, []byte("id,user_id,username,text,like_count,post_shortcode\n"+
		"n3,3,u3,Amazing!,4,NIKE1\n"+
		"n1,1,u1,Love this!,10,NIKE1\n"+
		"n2,2,u2,How much?,5,NIKE1\n"), 0o600)
	resB, err := app.CommitCommentImport(csvB, importer.CommentImportOptions{Label: "LEGACY_MIGRATION"})
	if err != nil || resB.Snapshot == nil {
		t.Fatalf("import B: %v", err)
	}
	if resA.Snapshot.ID == resB.Snapshot.ID {
		t.Fatalf("expected distinct snapshots for overlap test")
	}

	cur := []string{resA.Snapshot.ID, resB.Snapshot.ID}
	res, err := app.AnalyzeAudience(AudienceAnalysisRequest{CurrentSnapshotIDs: cur})
	if err != nil {
		t.Fatalf("AnalyzeAudience: %v", err)
	}
	if len(res.OverlapWarnings) == 0 {
		t.Fatalf("expected overlap warning for identical snapshots")
	}
	if res.OverlapWarnings[0].Kind != scope.OverlapIdentical || !res.OverlapWarnings[0].LikelyDuplicate {
		t.Fatalf("expected identical duplicate, got %+v", res.OverlapWarnings[0])
	}

	// Excluding one snapshot changes counts explicitly.
	resExcl, err := app.AnalyzeAudience(AudienceAnalysisRequest{CurrentSnapshotIDs: cur, ExcludeSnapshotIDs: []string{resB.Snapshot.ID}})
	if err != nil {
		t.Fatalf("AnalyzeAudience exclude: %v", err)
	}
	if len(resExcl.ExcludedSnapshots) != 1 || resExcl.Scope.SnapshotCount != 1 || resExcl.Scope.CommentCount != 3 || resExcl.Scope.Explicit != true {
		t.Fatalf("exclusion did not change scope: %+v excluded=%v", resExcl.Scope, resExcl.ExcludedSnapshots)
	}

	// Auto-dedup keeps one snapshot.
	resDedup, err := app.AnalyzeAudience(AudienceAnalysisRequest{CurrentSnapshotIDs: cur, DeduplicateSnapshots: true})
	if err != nil {
		t.Fatalf("AnalyzeAudience dedup: %v", err)
	}
	if resDedup.Scope.SnapshotCount != 1 || resDedup.Scope.CommentCount != 3 || len(resDedup.ExcludedSnapshots) != 1 {
		t.Fatalf("dedup did not collapse duplicates: %+v excluded=%v", resDedup.Scope, resDedup.ExcludedSnapshots)
	}

	// Same-post baseline is rejected instead of silently returning zero returning commenters.
	resBase, err := app.AnalyzeAudience(AudienceAnalysisRequest{
		CurrentSnapshotIDs:  []string{resA.Snapshot.ID},
		BaselineSnapshotIDs: []string{resB.Snapshot.ID},
	})
	if err != nil {
		t.Fatalf("AnalyzeAudience baseline: %v", err)
	}
	if resBase.BaselineWarning == "" || resBase.Summary.BaselineSelected {
		t.Fatalf("same-post baseline must warn and not be treated as selected baseline: warn=%q selected=%v", resBase.BaselineWarning, resBase.Summary.BaselineSelected)
	}
}
