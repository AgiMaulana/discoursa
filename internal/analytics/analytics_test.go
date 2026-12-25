package analytics

import (
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
)

func TestAudienceOverlapJaccardFixtureAndAmbiguity(t *testing.T) {
	// Fixture from spec: A={1,2,3}, B={2,3,4,5} => shared=2, union=5, Jaccard=40%
	groupA := CommentGroup{
		ID:   "A",
		Name: "Creator A",
		Comments: []models.Comment{
			{ID: "a1", UserID: "1", Username: "user1", Text: "Love this!"},
			{ID: "a2", UserID: "2", Username: "User2", Text: "How much?"},
			{ID: "a3", UserID: "3", Username: "user3", Text: "Great reel!"},
			// Conflicting handle with two different IDs + missing ID row
			{ID: "a4", UserID: "", Username: "conflict_handle", Text: "Ambiguous row"},
			{ID: "a5", UserID: "", Username: "", Text: "Completely anonymous"},
		},
	}
	groupB := CommentGroup{
		ID:   "B",
		Name: "Creator B",
		Comments: []models.Comment{
			{ID: "b1", UserID: "2", Username: "user2", Text: "Price please?"},
			{ID: "b2", UserID: "3", Username: "user3_renamed", Text: "Amazing"},
			{ID: "b3", UserID: "4", Username: "user4", Text: "Where to buy?"},
			{ID: "b4", UserID: "5", Username: "user5", Text: "Nice"},
			// Introduce conflicting IDs for conflict_handle
			{ID: "b5", UserID: "901", Username: "conflict_handle", Text: "ID 901"},
			{ID: "b6", UserID: "902", Username: "conflict_handle", Text: "ID 902"},
		},
	}

	// Clean A vs B fixture check first
	cleanRep := ComputeAudienceOverlap([]CommentGroup{
		{ID: "A", Name: "A", Comments: groupA.Comments[:3]},
		{ID: "B", Name: "B", Comments: groupB.Comments[:4]},
	})
	if len(cleanRep.Pairs) != 1 {
		t.Fatalf("expected 1 overlap pair, got %d", len(cleanRep.Pairs))
	}
	p := cleanRep.Pairs[0]
	if p.SharedCount != 2 || p.UnionCount != 5 || p.JaccardPct != 40.0 {
		t.Fatalf("expected shared=2, union=5, Jaccard=40.0%%; got shared=%d union=%d Jaccard=%.1f%%", p.SharedCount, p.UnionCount, p.JaccardPct)
	}

	// Ambiguous handle & missing ID disclosure check
	ambRep := ComputeAudienceOverlap([]CommentGroup{groupA, groupB})
	if len(ambRep.AmbiguousHandles) != 1 || ambRep.AmbiguousHandles[0] != "conflict_handle" {
		t.Fatalf("expected ambiguous handle conflict_handle reported, got %+v", ambRep.AmbiguousHandles)
	}
	if ambRep.UnresolvedRows != 2 {
		t.Fatalf("expected 2 unresolved rows (ambiguous handle + missing identity), got %d", ambRep.UnresolvedRows)
	}
}

func TestReturningCommentersAdvocatesAndExport(t *testing.T) {
	baseline := []models.Comment{
		{ID: "p0_1", UserID: "10", Username: "loyal_fan", Text: "Love this brand!", PostShortcode: "P0", LikeCount: 5},
		{ID: "p0_2", UserID: "20", Username: "one_timer", Text: "Nice", PostShortcode: "P0"},
	}
	current := []models.Comment{
		{ID: "p1_1", UserID: "10", Username: "loyal_fan", Text: "Amazing drop, love it!", PostShortcode: "P1", LikeCount: 12},
		{ID: "p2_1", UserID: "10", Username: "loyal_fan", Text: "Recommended banget!", PostShortcode: "P2", LikeCount: 8},
		{ID: "p1_2", UserID: "30", Username: "new_buyer", Text: "Harga berapa kak?", PostShortcode: "P1", LikeCount: 2},
		{ID: "p1_3", UserID: "40", Username: "emoji_user", Text: "🔥🔥🔥", PostShortcode: "P1"},
	}

	sum := ComputeAudienceSummary(current, baseline, "brand_official")
	if sum.ObservedComments != 4 || sum.SubstantiveComments != 3 || sum.SubstantiveRatePct != 75.0 {
		t.Fatalf("unexpected substantive stats: %+v", sum)
	}
	if sum.HeuristicIntentComments != 1 || sum.DistinctIntentCommenters != 1 {
		t.Fatalf("unexpected intent stats: %+v", sum)
	}
	if !sum.BaselineSelected || sum.ReturningCommenters == nil || *sum.ReturningCommenters != 1 {
		t.Fatalf("expected 1 returning commenter, got %+v", sum)
	}
	if sum.ReturningRatePct == nil || *sum.ReturningRatePct != 33.3 {
		t.Fatalf("expected returning rate 33.3%% (1/3 identified), got %v", sum.ReturningRatePct)
	}

	advocates := DiscoverAdvocates(current, 2, 2, "brand_official")
	if len(advocates) != 1 || advocates[0].PrimaryHandle != "loyal_fan" || advocates[0].DistinctPosts != 2 {
		t.Fatalf("expected 1 advocate (loyal_fan across 2 posts), got %+v", advocates)
	}

	groups := []CommentGroup{
		{ID: "g1", Name: "Baseline", Comments: baseline},
		{ID: "g2", Name: "Current", Comments: current},
	}
	overlap := ComputeAudienceOverlap(groups)
	creators := ComputeBaselineCreatorComparison(groups, "brand_official")
	if len(creators) != 2 {
		t.Fatalf("expected 2 creator baseline rows, got %d", len(creators))
	}

	tmp := t.TempDir()
	xlsxPath, err := ExportAudienceReport(sum, overlap, advocates, creators, filepath.Join(tmp, "audience"), "xlsx")
	if err != nil || filepath.Ext(xlsxPath) != ".xlsx" {
		t.Fatalf("ExportAudienceReport xlsx failed: %s err=%v", xlsxPath, err)
	}
	csvPath, err := ExportAudienceReport(sum, overlap, advocates, creators, filepath.Join(tmp, "audience"), "csv")
	if err != nil || filepath.Ext(csvPath) != ".csv" {
		t.Fatalf("ExportAudienceReport csv failed: %s err=%v", csvPath, err)
	}
}
