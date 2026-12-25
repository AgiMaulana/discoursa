package main

import (
	"strings"
	"testing"
	"time"
)

func TestDefaultCampaignNameDistinguishable(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 30, 0, 0, time.UTC)
	a := defaultCampaignName([]string{"https://www.instagram.com/p/POSTAAA11/", "https://www.instagram.com/reel/POSTBBB22/"}, now)
	b := defaultCampaignName([]string{"https://www.instagram.com/p/POSTCCC33/", "https://www.instagram.com/p/POSTDDD44/"}, now)
	if a == b {
		t.Fatalf("default campaign names must differ by shortcodes: %q", a)
	}
	if !strings.Contains(a, "POSTAAA11") || !strings.Contains(a, "POSTBBB22") || !strings.Contains(a, "2026-12-23") {
		t.Fatalf("expected shortcodes and date in %q", a)
	}
	extra := defaultCampaignName([]string{"AAAAA11111", "BBBBB22222", "CCCCC33333", "DDDDD44444"}, now)
	if !strings.Contains(extra, "AAAAA11111") || !strings.Contains(extra, "+1") {
		t.Fatalf("expected truncated shortcode list with +1 suffix in %q", extra)
	}
	invalid := defaultCampaignName([]string{"not a url"}, now)
	if !strings.Contains(invalid, "2026-12-23 10:30:00 UTC") {
		t.Fatalf("expected timestamp fallback in %q", invalid)
	}
}
