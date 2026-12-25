package indo

import (
	"testing"
	"time"
)

func TestAnalyzeCommentSlangMarketplaceAndSarcasm(t *testing.T) {
	// 1. Slang + TikTok Shop marketplace intent
	a1 := AnalyzeComment("Spill link keranjang kuning dong kak, racun banget auto co nih!", nil)
	if !a1.BuyingIntentBoost {
		t.Fatalf("expected buying intent boost, got %+v", a1)
	}
	if len(a1.MatchedSlang) < 3 {
		t.Fatalf("expected >=3 slang hits, got %+v", a1.MatchedSlang)
	}
	foundTikTok := false
	for _, ch := range a1.MarketplaceChannels {
		if ch == "TikTok Shop" {
			foundTikTok = true
		}
	}
	if !foundTikTok {
		t.Fatalf("expected TikTok Shop channel, got %+v", a1.MarketplaceChannels)
	}

	// 2. Context-aware sarcasm detection
	a2 := AnalyzeComment("bagus banget ya, baru dipakai sehari udah rusak 😂", nil)
	if !a2.IsSarcasm {
		t.Fatalf("expected sarcasm detection to trigger, got %+v", a2)
	}
	if a2.Sentiment != "negative" || !a2.ComplaintBoost {
		t.Fatalf("expected sarcastic complaint to flip negative, got %+v", a2)
	}

	// 3. Mixed language + Shopee + WhatsApp + custom terminology
	custom := []CustomTerm{
		{Term: "glowdrop", CanonicalMeaning: "Glow Drop Serum 30ml", Kind: "product_nickname"},
		{Term: "brandx", CanonicalMeaning: "Brand X", Kind: "competitor_alias"},
	}
	a3 := AnalyzeComment("Jujurly glowdrop ini lebih worth it daripada brandx, ada di toko oren atau admin wa?", custom)
	if a3.DetectedLanguage != "mixed" {
		t.Fatalf("expected mixed language, got %q", a3.DetectedLanguage)
	}
	if len(a3.MatchedCustomTerms) != 2 {
		t.Fatalf("expected 2 custom terms matched, got %+v", a3.MatchedCustomTerms)
	}
	if len(a3.CompetitorMentions) != 1 || a3.CompetitorMentions[0] != "Brand X" {
		t.Fatalf("expected competitor mention Brand X, got %+v", a3.CompetitorMentions)
	}
	if len(a3.MarketplaceChannels) != 2 {
		t.Fatalf("expected Shopee and WhatsApp channels, got %+v", a3.MarketplaceChannels)
	}
}

func TestLocalCampaignCalendar(t *testing.T) {
	ref := time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC)
	events := LocalCampaignCalendar(ref)
	if len(events) == 0 {
		t.Fatal("expected upcoming Indonesian campaign events")
	}
	foundRamadan := false
	foundPayday := false
	for _, ev := range events {
		if ev.ID == "ramadan-2026" {
			foundRamadan = true
		}
		if ev.Category == "payday" {
			foundPayday = true
		}
	}
	if !foundRamadan || !foundPayday {
		t.Fatalf("expected both Ramadan and Payday in calendar: %+v", events)
	}
}
