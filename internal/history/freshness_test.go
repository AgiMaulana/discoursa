package history

import (
	"testing"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
)

func TestComputeDiffSplitsNewlyPostedFromNewlyCaptured(t *testing.T) {
	prevAt := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	prev := &Snapshot{
		Entry: Entry{ID: "prev", ScrapedAt: prevAt.Format(time.RFC3339)},
		Comments: []models.Comment{
			{ID: "old-1", Username: "a", Text: "existing", CreatedAt: prevAt.Add(-time.Hour).Format(time.RFC3339)},
		},
	}
	// Posted before the previous collection but missing from that snapshot, plus one after.
	current := []models.Comment{
		{ID: "old-1", Username: "a", Text: "existing", CreatedAt: prevAt.Add(-time.Hour).Format(time.RFC3339)},
		{ID: "missed-old", Username: "b", Text: "missed before", CreatedAt: prevAt.Add(-48 * time.Hour).Format(time.RFC3339)},
		{ID: "fresh", Username: "c", Text: "posted after", CreatedAt: prevAt.Add(30 * time.Minute).Format(time.RFC3339)},
		{ID: "undated", Username: "d", Text: "no time"},
	}
	diff := ComputeDiff(prev, current)
	if diff.NewCount != 3 {
		t.Fatalf("expected 3 new IDs, got %+v", diff)
	}
	if diff.NewlyPostedCount != 1 || len(diff.NewlyPostedIDs) != 1 || diff.NewlyPostedIDs[0] != "fresh" {
		t.Fatalf("newly posted split wrong: %+v", diff)
	}
	if diff.NewlyCapturedCount != 2 || len(diff.OldCommentsCapturedPlus1) != 2 {
		t.Fatalf("newly captured split wrong: %+v", diff)
	}
	if diff.Label == "" {
		t.Fatal("expected a descriptive label")
	}
}
