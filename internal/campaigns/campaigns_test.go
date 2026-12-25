package campaigns

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestExactKOLCostEfficiencyFixtureAndEdgeCases(t *testing.T) {
	// Spec exact arithmetic check:
	// Rp8,000,000 spend / 400 observed intent comments = Rp20,000 per observed intent comment
	// Multi-post deal with same CollaborationID must NOT double allocate!
	metrics := []store.BusinessMetric{
		{CollaborationID: "deal_A", CreatorLabel: "@kol_1", PostShortcode: "P1", MetricName: "collaboration_fee", Value: 8000000, Currency: "IDR"},
		{CollaborationID: "deal_A", CreatorLabel: "@kol_1", PostShortcode: "P2", MetricName: "collaboration_fee", Value: 8000000, Currency: "IDR"},
		{MetricName: "attributed_revenue", Value: 24000000, Currency: "IDR"},
	}

	ce := ComputeCostEfficiency(metrics, 400, 250, 800)
	if ce.Currency != "IDR" || ce.CurrencyMixed {
		t.Fatalf("expected single currency IDR, got %+v", ce)
	}
	if ce.AllocatedSpend == nil || *ce.AllocatedSpend != 8000000 {
		t.Fatalf("expected deduplicated spend 8000000, got %v", ce.AllocatedSpend)
	}
	if ce.CostPerIntentComment == nil || *ce.CostPerIntentComment != 20000 {
		t.Fatalf("expected CostPerIntentComment=20000, got %v", ce.CostPerIntentComment)
	}
	if ce.CostPerDistinctIntentCommenter == nil || *ce.CostPerDistinctIntentCommenter != 32000 {
		t.Fatalf("expected CostPerDistinctIntentCommenter=32000 (8M/250), got %v", ce.CostPerDistinctIntentCommenter)
	}
	if ce.CostPerSubstantiveComment == nil || *ce.CostPerSubstantiveComment != 10000 {
		t.Fatalf("expected CostPerSubstantiveComment=10000 (8M/800), got %v", ce.CostPerSubstantiveComment)
	}
	if ce.ROAS == nil || *ce.ROAS != 3.0 {
		t.Fatalf("expected ROAS=3.0, got %v", ce.ROAS)
	}
	if ce.RevenueReturnPct == nil || *ce.RevenueReturnPct != 200.0 {
		t.Fatalf("expected RevenueReturnPct=200.0%%, got %v", ce.RevenueReturnPct)
	}

	// Zero intent comments -> CostPerIntentComment must be nil (N/A)
	ceZero := ComputeCostEfficiency(metrics[:1], 0, 0, 10)
	if ceZero.CostPerIntentComment != nil || ceZero.CostPerDistinctIntentCommenter != nil {
		t.Fatalf("expected N/A (nil) when intent denominator is 0, got %+v", ceZero)
	}

	// Mixed currencies -> CurrencyMixed=true and monetary aggregates nil
	mixed := ComputeCostEfficiency([]store.BusinessMetric{
		{MetricName: "collaboration_fee", Value: 8000000, Currency: "IDR"},
		{MetricName: "collaboration_fee", Value: 500, Currency: "USD"},
	}, 100, 80, 200)
	if !mixed.CurrencyMixed || mixed.AllocatedSpend != nil || mixed.CostPerIntentComment != nil {
		t.Fatalf("mixed currencies must not aggregate, got %+v", mixed)
	}
}

func TestThreeCreatorGroupsCompetitorsAndWorkbookExport(t *testing.T) {
	mkComments := func(prefix, sc string, nIntent, nNoise int) []models.Comment {
		var out []models.Comment
		for i := 0; i < nIntent; i++ {
			out = append(out, models.Comment{
				ID:            fmt.Sprintf("%s_i_%d", prefix, i),
				UserID:        fmt.Sprintf("u_%d", i),
				Username:      fmt.Sprintf("user_%d", i),
				Text:          "Harga berapa kak? Mau beli!",
				PostShortcode: sc,
				LikeCount:     3,
			})
		}
		for i := 0; i < nNoise; i++ {
			out = append(out, models.Comment{
				ID:            fmt.Sprintf("%s_n_%d", prefix, i),
				UserID:        fmt.Sprintf("noise_%s_%d", prefix, i),
				Username:      fmt.Sprintf("noise_%s_%d", prefix, i),
				Text:          "🔥🔥",
				PostShortcode: sc,
			})
		}
		return out
	}

	inputs := []GroupInput{
		{
			GroupID: "g_brand", GroupName: "Own Brand", Role: "own_brand",
			Posts:       []store.Post{{Shortcode: "B1", Format: "reel", PublicLikeCount: ptrInt(1000)}},
			CampaignMap: []store.CampaignPost{{Shortcode: "B1", ProductTag: "Serum", CreativeAngle: "Demo"}},
			Comments:    mkComments("b", "B1", 10, 2),
			Metrics:     []store.BusinessMetric{{MetricName: "campaign_spend", Value: 1000000, Currency: "IDR"}},
		},
		{
			GroupID: "g_kol1", GroupName: "KOL Alpha", Role: "creator",
			Posts:       []store.Post{{Shortcode: "K1", Format: "reel"}},
			CampaignMap: []store.CampaignPost{{Shortcode: "K1", ProductTag: "Serum", CreativeAngle: "Review"}},
			Comments:    mkComments("k1", "K1", 6, 4),
			Metrics:     []store.BusinessMetric{{MetricName: "collaboration_fee", Value: 600000, Currency: "IDR"}},
		},
		{
			GroupID: "g_comp", GroupName: "Competitor X", Role: "competitor",
			Posts:    []store.Post{{Shortcode: "C1", Format: "carousel"}},
			Comments: mkComments("c", "C1", 4, 1),
		},
	}

	rep := EvaluateCampaignGroups(inputs, "own_brand")
	if len(rep.Groups) != 3 {
		t.Fatalf("expected 3 group rows, got %d", len(rep.Groups))
	}
	if len(rep.Overlap.Pairs) != 3 {
		t.Fatalf("expected 3 pairwise overlaps among 3 groups, got %d", len(rep.Overlap.Pairs))
	}
	if len(rep.ContentPerformance) < 2 {
		t.Fatalf("expected content performance breakdown, got %+v", rep.ContentPerformance)
	}
	if len(rep.CompetitorTopics) == 0 {
		t.Fatalf("expected shared topic comparison rows")
	}

	// Benchmark delta check
	cur := analytics.ComputeAudienceSummary(inputs[0].Comments, nil, "")
	base := analytics.ComputeAudienceSummary(inputs[2].Comments, nil, "")
	deltas := ComputeBenchmarkDelta(cur, &base)
	if len(deltas) != 4 || deltas[0].AbsoluteDelta == nil || *deltas[0].AbsoluteDelta != 7 {
		t.Fatalf("unexpected benchmark deltas: %+v", deltas)
	}
	deltasNoBase := ComputeBenchmarkDelta(cur, nil)
	if deltasNoBase[0].AbsoluteDelta != nil || deltasNoBase[0].PercentDelta != nil {
		t.Fatalf("expected N/A when baseline absent: %+v", deltasNoBase[0])
	}

	out, err := ExportCampaignStrategyWorkbook(rep, filepath.Join(t.TempDir(), "campaign_strategy.xlsx"))
	if err != nil || filepath.Ext(out) != ".xlsx" {
		t.Fatalf("ExportCampaignStrategyWorkbook failed: %s err=%v", out, err)
	}
}
