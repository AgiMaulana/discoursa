package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/scope"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestClassificationReviewAndHumanAdjustments(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.dbPath = filepath.Join(tmp, "cls.db")
	app.aiConfigStore = insights.NewFileOnlyConfigStore(tmp)
	t.Cleanup(func() {
		if app.dbStore != nil {
			_ = app.dbStore.Close()
		}
	})

	csv := filepath.Join(tmp, "c.csv")
	_ = os.WriteFile(csv, []byte("id,user_id,username,text,like_count,post_shortcode\n"+
		"c1,1,u1,Where to buy this serum?,10,NIKE1\n"+
		"c2,2,u2,Love this serum!,8,NIKE1\n"+
		"c3,3,u3,This product is worst and refund please,5,NIKE1\n"), 0o600)
	res, err := app.CommitCommentImport(csv, importer.CommentImportOptions{Label: "Nike"})
	if err != nil || res.Snapshot == nil {
		t.Fatalf("import: %v", err)
	}
	snapID := res.Snapshot.ID

	// 1. Review with no adjustments reports evidence, definitions, and heuristic status.
	review, err := app.GetClassificationReview(ClassificationReviewRequest{SnapshotIDs: []string{snapID}})
	if err != nil {
		t.Fatalf("GetClassificationReview: %v", err)
	}
	if len(review.Rules) == 0 || len(review.Categories) != len(review.Rules) {
		t.Fatalf("rules/categories missing: rules=%d cats=%d", len(review.Rules), len(review.Categories))
	}
	intentCat := findCat(review.Categories, "buying_intent")
	if intentCat == nil || intentCat.MatchedCount != 1 || intentCat.Status != "heuristic_estimate" || len(intentCat.EvidenceSample) == 0 {
		t.Fatalf("buying_intent summary wrong: %+v", intentCat)
	}
	if intentCat.EvidenceSample[0].Text == "" || intentCat.EvidenceSample[0].CommentID != "c1" {
		t.Fatalf("evidence not linked to comment: %+v", intentCat.EvidenceSample[0])
	}
	// Zero at current rules must not be indistinguishable from insufficient evidence.
	noiseCat := findCat(review.Categories, "noise")
	if noiseCat == nil || noiseCat.Status != "insufficient_evidence" {
		t.Fatalf("expected insufficient_evidence for tiny sample: %+v", noiseCat)
	}

	// 2. Exclude the buying-intent false positive and confirm the risk label.
	if _, err := app.SaveClassificationAdjustment(store.ClassificationAdjustment{
		SnapshotID: snapID, CommentID: "c1", Category: "buying_intent",
		Action: scope.ActionExclude, Original: true,
	}); err != nil {
		t.Fatalf("exclude c1: %v", err)
	}
	if _, err := app.SaveClassificationAdjustment(store.ClassificationAdjustment{
		SnapshotID: snapID, CommentID: "c3", Category: "risk",
		Action: scope.ActionConfirm, Original: true,
	}); err != nil {
		t.Fatalf("confirm c3: %v", err)
	}

	review2, err := app.GetClassificationReview(ClassificationReviewRequest{SnapshotIDs: []string{snapID}})
	if err != nil {
		t.Fatalf("GetClassificationReview 2: %v", err)
	}
	intent2 := findCat(review2.Categories, "buying_intent")
	if intent2.MatchedCount != 0 || intent2.ExcludedCount != 1 || intent2.Status != "human_reviewed" {
		t.Fatalf("exclusion did not alter aggregates: %+v", intent2)
	}
	risk2 := findCat(review2.Categories, "risk")
	if risk2.ConfirmedCount != 1 || risk2.Status != "human_reviewed" {
		t.Fatalf("confirmation not reflected: %+v", risk2)
	}

	// 3. Audience analysis must reflect the exclusion in aggregate buying-intent count.
	aud, err := app.AnalyzeAudience(AudienceAnalysisRequest{CurrentSnapshotIDs: []string{snapID}})
	if err != nil {
		t.Fatalf("AnalyzeAudience: %v", err)
	}
	if aud.Summary.HeuristicIntentComments != 0 {
		t.Fatalf("excluded buying_intent still counted: %d", aud.Summary.HeuristicIntentComments)
	}
	if aud.Summary.RiskComments != 1 {
		t.Fatalf("expected risk comment count 1: %d", aud.Summary.RiskComments)
	}

	// 4. Confirming a false-negative buying intent then re-running changes aggregate upward.
	if _, err := app.SaveClassificationAdjustment(store.ClassificationAdjustment{
		SnapshotID: snapID, CommentID: "c2", Category: "buying_intent",
		Action: scope.ActionCorrect, Original: false, Corrected: true,
	}); err != nil {
		t.Fatalf("correct c2 in: %v", err)
	}
	aud2, err := app.AnalyzeAudience(AudienceAnalysisRequest{CurrentSnapshotIDs: []string{snapID}})
	if err != nil {
		t.Fatalf("AnalyzeAudience 2: %v", err)
	}
	if aud2.Summary.HeuristicIntentComments != 1 {
		t.Fatalf("corrected-in buying_intent not counted: %d", aud2.Summary.HeuristicIntentComments)
	}

	// 5. Deleting the exclusion restores rule output.
	if err := app.DeleteClassificationAdjustment(snapID, "c1", "buying_intent"); err != nil {
		t.Fatalf("delete adjustment: %v", err)
	}
	aud3, err := app.AnalyzeAudience(AudienceAnalysisRequest{CurrentSnapshotIDs: []string{snapID}})
	if err != nil {
		t.Fatalf("AnalyzeAudience 3: %v", err)
	}
	if aud3.Summary.HeuristicIntentComments != 2 {
		t.Fatalf("deleting exclusion did not restore rule count (expected 2): %d", aud3.Summary.HeuristicIntentComments)
	}
}

func findCat(cats []scope.ClassificationCategorySummary, key string) *scope.ClassificationCategorySummary {
	for i := range cats {
		if cats[i].Category == key {
			return &cats[i]
		}
	}
	return nil
}
