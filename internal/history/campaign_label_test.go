package history

import (
	"strings"
	"testing"
)

func TestSaveCampaignSnapshotFallbackLabelDistinguishable(t *testing.T) {
	now := "2026-12-23T10:30:00Z"
	l1 := defaultCampaignLabel([]string{"POSTAAA11", "POSTBBB22"}, 2, now)
	l2 := defaultCampaignLabel([]string{"POSTCCC33", "POSTDDD44"}, 2, now)
	if l1 == l2 {
		t.Fatalf("fallback labels must differ by shortcodes: %q", l1)
	}
	if !strings.Contains(l1, "POSTAAA11") || !strings.Contains(l1, "2026-12-23") {
		t.Fatalf("expected shortcodes and date in %q", l1)
	}
	fallback := defaultCampaignLabel(nil, 2, "bad-date")
	if !strings.HasPrefix(fallback, "Campaign (2 posts)") || !strings.Contains(fallback, "UTC") {
		t.Fatalf("expected timestamp fallback in %q", fallback)
	}
}
