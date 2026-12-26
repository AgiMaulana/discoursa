package content

import (
	"context"
	"testing"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestContentStudioGapRepurposeCreativeLabFatigueAndUGC(t *testing.T) {
	posts := []store.Post{
		{Shortcode: "P1", Caption: "Kenapa kulit masih berminyak? Solusi serum bebas kilap! Klik link di bio", PublishedAt: "2026-11-01T10:00:00Z"},
		{Shortcode: "P2", Caption: "3 tips glowing cepat dengan tutorial pagi ini! Save dan bagikan", PublishedAt: "2026-11-10T10:00:00Z"},
		{Shortcode: "P3", Caption: "Stop overclaim! Ini hasil testimoni nyata. Komen di bawah", PublishedAt: "2026-11-20T10:00:00Z"},
	}
	cposts := []store.CampaignPost{
		{Shortcode: "P1", CreativeAngle: "Oil Control"},
		{Shortcode: "P2", CreativeAngle: "Oil Control"},
		{Shortcode: "P3", CreativeAngle: "Social Proof"},
	}
	comments := []models.Comment{
		{ID: "c1", Username: "u1", Text: "Ongkir ke Bandung berapa kak? Mau checkout Shopee!", LikeCount: 10, PostShortcode: "P1"},
		{ID: "c2", Username: "u2", Text: "Apakah aman untuk bumil dan kulit sensitif?", LikeCount: 8, PostShortcode: "P1"},
		{ID: "c3", Username: "u3", Text: "Spill link keranjang kuning dong mau beli!", LikeCount: 6, PostShortcode: "P1"},
		{ID: "c4", Username: "u4", Text: "Suka banget serumnya bikin wajah glowing dan halus banget!", LikeCount: 15, PostShortcode: "P1"},
		{ID: "c5", Username: "u5", Text: "Nice post", LikeCount: 1, PostShortcode: "P2"},
		{ID: "c6", Username: "u6", Text: "Worth it banget, terbaik dan cocok di kulit aku!", LikeCount: 12, PostShortcode: "P3"},
	}

	// 1. Gap Analysis
	gaps := AnalyzeContentGaps(comments, posts, nil, nil)
	if len(gaps) == 0 {
		t.Fatal("expected content gaps")
	}

	// 2. Repurposing 1 insight -> 4 formats
	bundle, err := RepurposeInsight(context.Background(), nil, DraftRequest{
		WorkspaceID:    "default",
		TopicTitle:     "Shipping & Sensitive Skin FAQ",
		SourceComments: comments[:3],
	})
	if err != nil || len(bundle.Artifacts) != 4 {
		t.Fatalf("expected 4 repurposed artifacts, got %d err=%v", len(bundle.Artifacts), err)
	}

	// 3. Creative Performance Lab & Fatigue Detection
	lab := EvaluateCreativePerformance(posts, cposts, comments)
	if lab.AnalyzedPosts != 3 || len(lab.HookComparison) == 0 || len(lab.CTAComparison) == 0 {
		t.Fatalf("unexpected creative lab output: %+v", lab)
	}
	if len(lab.FatigueSignals) == 0 || lab.FatigueSignals[0].Status != "fatigued" {
		t.Fatalf("expected Oil Control theme to show fatigue (4 comments -> 1 comment), got %+v", lab.FatigueSignals)
	}

	// 4. Calendar Suggestions
	cal := SuggestEditorialCalendar("default", gaps, time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC))
	if len(cal) == 0 {
		t.Fatal("expected editorial calendar suggestions")
	}

	// 5. UGC Discovery
	ugc := DiscoverUGCCandidates("default", comments, 10)
	if len(ugc) < 2 {
		t.Fatalf("expected >=2 UGC testimonial candidates, got %+v", ugc)
	}
}

func TestCreativeLabCreatorScoring(t *testing.T) {
	posts := []store.Post{
		{Shortcode: "TUT1", Caption: "How to shoot cinematic reels with natural light? Save this for later!", PublishedAt: "2026-12-20T10:00:00Z"},
	}
	comments := []models.Comment{
		{ID: "1", PostShortcode: "TUT1", Username: "a", Text: "Love this tutorial! Super helpful and clear breakdown!", LikeCount: 15},
		{ID: "2", PostShortcode: "TUT1", Username: "b", Text: "How did you meter the shadows without blowing out the highlights?", LikeCount: 12},
	}
	brandRep := EvaluateCreativePerformanceWithMode(posts, nil, comments, store.ProfileModeBrand)
	creatorRep := EvaluateCreativePerformanceWithMode(posts, nil, comments, store.ProfileModeCreator)
	if creatorRep.ScoringMode != store.ProfileModeCreator {
		t.Fatalf("expected creator scoring mode, got %q", creatorRep.ScoringMode)
	}
	if len(creatorRep.HookComparison) == 0 || len(brandRep.HookComparison) == 0 {
		t.Fatalf("expected hook comparison rows")
	}
	// With 0% buying intent but high substantive discussion, praise, and questions, creator score should exceed brand score
	if creatorRep.HookComparison[0].PerformanceScore <= brandRep.HookComparison[0].PerformanceScore {
		t.Fatalf("expected creator score (%.1f) > brand score (%.1f) for non-commercial high-engagement content",
			creatorRep.HookComparison[0].PerformanceScore, brandRep.HookComparison[0].PerformanceScore)
	}
}
