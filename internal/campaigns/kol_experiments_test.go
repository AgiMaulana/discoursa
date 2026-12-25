package campaigns

import (
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestKOLFraudBudgetSimulatorAndExperimentEvaluation(t *testing.T) {
	groups := []GroupInput{
		{
			GroupID: "g1", GroupName: "@nadia_organic", Role: "creator",
			Comments: []models.Comment{
				{ID: "1", Username: "u1", Text: "Harga berapa kak? Mau beli serum bebas kilap ini!", LikeCount: 5, PostShortcode: "A1"},
				{ID: "2", Username: "u2", Text: "Spill link keranjang kuning dong, cocok buat kulit berminyak?", LikeCount: 8, PostShortcode: "A1"},
				{ID: "3", Username: "u3", Text: "Beneran bebas kilap dan worth it banget!", LikeCount: 10, PostShortcode: "A1"},
				{ID: "4", Username: "u4", Text: "Ada di Shopee kak? Mau checkout sekarang!", LikeCount: 4, PostShortcode: "A1"},
				{ID: "5", Username: "u5", Text: "Kapan restock ukuran travel size?", LikeCount: 3, PostShortcode: "A1"},
			},
			Metrics: []store.BusinessMetric{
				{MetricName: "collaboration_fee", Value: 2000000, Currency: "IDR"},
			},
		},
		{
			GroupID: "g2", GroupName: "@bot_pod_kol", Role: "creator",
			Comments: []models.Comment{
				{ID: "b1", Username: "x1", Text: "🔥🔥🔥", PostShortcode: "B1"},
				{ID: "b2", Username: "x2", Text: "🔥🔥", PostShortcode: "B1"},
				{ID: "b3", Username: "x3", Text: "Keren banget kak sukses selalu", PostShortcode: "B1"},
				{ID: "b4", Username: "x4", Text: "Keren banget kak sukses selalu", PostShortcode: "B1"},
				{ID: "b5", Username: "x5", Text: "Keren banget kak sukses selalu", PostShortcode: "B1"},
				{ID: "b6", Username: "x6", Text: "❤️❤️", PostShortcode: "B1"},
				{ID: "b7", Username: "x7", Text: "😍😍", PostShortcode: "B1"},
			},
		},
	}

	shortlist := []store.KOLShortlistItem{
		{
			CreatorHandle:           "nadia_organic",
			DisplayLabel:            "@nadia_organic",
			Tier:                    "micro",
			EstimatedFee:            2000000,
			Currency:                "IDR",
			DisclosureAdTag:         true,
			DisclosurePaidPartner:   true,
			DisclosureClaimsChecked: true,
			DisclosureBriefApproved: true,
		},
	}

	kols := EvaluateKOLIntelligence(groups, []string{"bebas kilap"}, shortlist)
	if len(kols) != 2 {
		t.Fatalf("expected 2 KOL intelligence rows, got %d", len(kols))
	}
	if kols[0].CreatorName != "@nadia_organic" || kols[0].RenewalRecommendation != "Renew" || kols[0].DisclosureCompliancePct != 100 {
		t.Fatalf("expected @nadia_organic to be top Clean Renew creator, got %+v", kols[0])
	}
	if kols[1].AuthenticityStatus != "High Suspicion" || len(kols[1].FraudFlags) < 2 {
		t.Fatalf("expected @bot_pod_kol flagged for high suspicion, got %+v", kols[1])
	}

	sim := SimulateBudgetAllocation(10000000, "IDR", kols, shortlist)
	if len(sim.Allocations) != 1 || sim.Allocations[0].CreatorName != "@nadia_organic" {
		t.Fatalf("expected budget simulator to exclude high-suspicion creator and allocate to organic KOL, got %+v", sim)
	}

	// Experiment A/B evaluation
	exp := store.CampaignExperiment{
		Title:              "Hook Test",
		VariantALabel:      "Direct Promo",
		VariantBLabel:      "Question Hook",
		VariantAShortcodes: []string{"B1"},
		VariantBShortcodes: []string{"A1"},
		PrimaryMetric:      "intent_rate",
	}
	allComments := append(append([]models.Comment{}, groups[0].Comments...), groups[1].Comments...)
	ev := EvaluateExperiment(exp, allComments)
	if ev.SuggestedWinner != "Question Hook" || ev.ValueB <= ev.ValueA {
		t.Fatalf("expected Question Hook to win A/B test, got %+v", ev)
	}
}
