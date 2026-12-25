package history

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/models"
)

func TestStoreSaveLoadDiffAndPrune(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)
	st.maxEntries = 3

	first := &models.ScrapeResult{
		Shortcode: "POST01",
		PostURL:   "https://www.instagram.com/p/POST01/",
		Comments: []models.Comment{
			{ID: "1", Username: "alice", Text: "Love it!", LikeCount: 10},
			{ID: "2", Username: "bob", Text: "How much?", LikeCount: 2},
		},
	}

	e1, err := st.SavePostSnapshot(first, []string{"/tmp/p1.xlsx"})
	if err != nil {
		t.Fatalf("SavePostSnapshot error: %v", err)
	}

	// Verify 0600 permissions on snapshot file
	info, err := os.Stat(filepath.Join(st.snapshotsDir(), e1.SnapshotFile))
	if err != nil {
		t.Fatalf("stat snapshot: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("expected 0600 permissions, got %o", perm)
	}

	// Diff against a newer scrape of the same post
	prevSnap, err := st.FindLatestForShortcode("POST01")
	if err != nil || prevSnap == nil {
		t.Fatalf("FindLatestForShortcode failed: snap=%v err=%v", prevSnap, err)
	}
	newer := []models.Comment{
		{ID: "1", Username: "alice", Text: "Love it!", LikeCount: 25}, // +15 likes
		{ID: "2", Username: "bob", Text: "How much?", LikeCount: 2},
		{ID: "3", Username: "carol", Text: "Just arrived!", LikeCount: 4}, // new
	}
	diff := ComputeDiff(prevSnap, newer)
	if diff.NewCount != 1 || diff.NewCommentIDs[0] != "3" {
		t.Fatalf("unexpected diff new comments: %+v", diff)
	}
	if diff.TotalLikeGain != 15 || diff.LikeDeltas["1"] != 15 {
		t.Fatalf("unexpected like deltas: %+v", diff)
	}
	if diff.NewlyPostedCount != 0 || diff.NewlyCapturedCount != 1 {
		t.Fatalf("undated new comment must be classified as newly captured, not newly posted: %+v", diff)
	}

	// Save campaign snapshot + extra entries to test retention pruning (max=3)
	camp := &exporter.CampaignResult{
		CampaignName: "Q4 Launch",
		Posts:        []exporter.PostSummary{{Shortcode: "POST01", ScrapedCount: 2}, {Shortcode: "POST02", ScrapedCount: 1}},
		CombinedComments: []models.Comment{
			{ID: "1", Username: "alice", PostShortcode: "POST01"},
			{ID: "9", Username: "dave", PostShortcode: "POST02"},
		},
	}
	eCamp, err := st.SaveCampaignSnapshot(camp, nil)
	if err != nil {
		t.Fatalf("SaveCampaignSnapshot error: %v", err)
	}
	_, _ = st.SavePostSnapshot(&models.ScrapeResult{Shortcode: "POST03"}, nil)
	_, _ = st.SavePostSnapshot(&models.ScrapeResult{Shortcode: "POST04"}, nil)

	entries, err := st.ListEntries()
	if err != nil {
		t.Fatalf("ListEntries error: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected retention cap of 3, got %d", len(entries))
	}

	loaded, err := st.LoadSnapshot(eCamp.ID)
	if err != nil {
		t.Fatalf("LoadSnapshot campaign error: %v", err)
	}
	if len(loaded.Posts) != 2 || len(loaded.Comments) != 2 {
		t.Fatalf("unexpected loaded campaign snapshot: %+v", loaded)
	}

	if err := st.DeleteEntry(eCamp.ID); err != nil {
		t.Fatalf("DeleteEntry error: %v", err)
	}
	afterDel, _ := st.ListEntries()
	if len(afterDel) != 2 {
		t.Fatalf("expected 2 entries after delete, got %d", len(afterDel))
	}
}

func TestTriagePersistence(t *testing.T) {
	st := NewStore(t.TempDir())

	if _, err := st.SaveTriageItem("POST01", "c1", TriageItem{Tag: "invalid"}); err == nil {
		t.Fatalf("expected error on invalid triage tag")
	}

	all, err := st.SaveTriageItem("POST01", "c1", TriageItem{Tag: "support", Note: "Escalated to CX"})
	if err != nil {
		t.Fatalf("SaveTriageItem error: %v", err)
	}
	if all["c1"].Tag != "support" || all["c1"].Note != "Escalated to CX" {
		t.Fatalf("unexpected triage saved: %+v", all)
	}

	loaded, err := st.GetTriage("POST01")
	if err != nil || loaded["c1"].Tag != "support" {
		t.Fatalf("GetTriage failed: %+v err=%v", loaded, err)
	}

	// Clearing tag & note removes item
	cleared, err := st.SaveTriageItem("POST01", "c1", TriageItem{})
	if err != nil {
		t.Fatalf("clear triage error: %v", err)
	}
	if _, exists := cleared["c1"]; exists {
		t.Fatalf("expected triage entry to be removed when empty")
	}
}
