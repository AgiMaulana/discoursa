package intelligence

import (
	"testing"
	"time"

	"github.com/AgiMaulana/discoursa/internal/inbox"
	"github.com/AgiMaulana/discoursa/internal/indo"
	"github.com/AgiMaulana/discoursa/internal/models"
)

func TestMarketingIntelligenceAllSevenToolsPersonasAndBrief(t *testing.T) {
	base := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	comments := []models.Comment{
		{ID: "1", Username: "u1", Text: "Ongkir ke Surabaya mahal banget kak, ada gratis ongkir di Shopee?", LikeCount: 12, CreatedAtTimestamp: base.Unix()},
		{ID: "2", Username: "u2", Text: "Tolong bikin travel size atau ukuran kecil dong buat dibawa liburan!", LikeCount: 20, CreatedAtTimestamp: base.Add(1 * time.Hour).Unix()},
		{ID: "3", Username: "u3", Text: "Aku pindah ke sini dari brandx gara-gara pengiriman mereka lama banget", LikeCount: 8, CreatedAtTimestamp: base.Add(2 * time.Hour).Unix()},
		{ID: "4", Username: "u4", Text: "Harganya worth it dan terjangkau, praktis banget dipakai pagi hari!", LikeCount: 15, CreatedAtTimestamp: base.Add(3 * time.Hour).Unix()},
		{ID: "5", Username: "u5", Text: "Spill link keranjang kuning dong, mau auto co serum bebas kilap ini!", LikeCount: 9, CreatedAtTimestamp: base.Add(4 * time.Hour).Unix()},
		{ID: "6", Username: "u6", Text: "Beneran bebas kilap 12 jam? Aman buat kulit sensitif dan sudah BPOM?", LikeCount: 6, CreatedAtTimestamp: base.Add(5 * time.Hour).Unix()},
		{ID: "7", Username: "u7", Text: "bagus banget ya, baru dipakai sehari udah rusak 😂", LikeCount: 18, CreatedAtTimestamp: base.Add(6 * time.Hour).Unix()},
		{ID: "8", Username: "u8", Text: "Harga makin mahal sekarang, overprice dibanding bulan lalu", LikeCount: 7, CreatedAtTimestamp: base.Add(7 * time.Hour).Unix()},
		{ID: "9", Username: "u9", Text: "Kapan restock ukuran kecil kak? Mau beli lagi botol ke 2 nih!", LikeCount: 14, CreatedAtTimestamp: base.Add(8 * time.Hour).Unix()},
		{ID: "10", Username: "u10", Text: "Racun banget! Bebas kilap beneran nampol!", LikeCount: 11, CreatedAtTimestamp: base.Add(9 * time.Hour).Unix()},
	}
	custom := []indo.CustomTerm{
		{Term: "brandx", CanonicalMeaning: "Brand X", Kind: "competitor_alias"},
	}

	mi := AnalyzeMarketingIntelligence(comments, custom, []string{"bebas kilap"})
	if len(mi.PurchaseBarriers) == 0 {
		t.Fatal("expected purchase barriers")
	}
	if len(mi.UnmetDemand) == 0 {
		t.Fatal("expected unmet demand findings")
	}
	if len(mi.CompetitorSwitching) == 0 {
		t.Fatal("expected competitor switching signals")
	}
	if mi.PricingPerception.PriceMentionCount == 0 {
		t.Fatal("expected pricing perception signals")
	}
	if len(mi.BrandAssociations) == 0 {
		t.Fatal("expected brand associations")
	}
	if len(mi.CustomerJourney) != 4 {
		t.Fatalf("expected 4 customer journey stages, got %d", len(mi.CustomerJourney))
	}
	if mi.MessageRecall.MatchedComments < 3 || mi.MessageRecall.RecallPct <= 0 {
		t.Fatalf("expected message recall for 'bebas kilap', got %+v", mi.MessageRecall)
	}
	if mi.IndonesianSignals.SarcasmCount != 1 {
		t.Fatalf("expected 1 sarcastic comment, got %d", mi.IndonesianSignals.SarcasmCount)
	}

	personas := BuildAudiencePersonas(comments, custom)
	if len(personas) < 3 {
		t.Fatalf("expected >=3 personas, got %+v", personas)
	}

	trends := AnalyzeTrends(comments, custom)
	if len(trends.RecurringRequests) == 0 || len(trends.RisingSlang) == 0 {
		t.Fatalf("expected trend radar signals, got %+v", trends)
	}

	brief := GenerateDailyBrief(inbox.MorningSummary{
		ComplaintsAwaiting: 2,
		PotentialCustomers: 3,
		ReputationRisks:    1,
		TestimonialOpps:    2,
		TotalOpen:          8,
	}, mi, trends, base.Add(24*time.Hour))
	if brief.Markdown == "" || len(brief.RecommendedActions) < 3 {
		t.Fatalf("expected rich daily brief, got %+v", brief)
	}
}
