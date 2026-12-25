package inbox

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/scope"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestInboxSyncMorningSummaryApprovalAndReply(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "inbox.db"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	comments := []models.Comment{
		{ID: "c1", Username: "angry_user", Text: "bagus banget ya, baru dipakai sehari udah rusak 😂", LikeCount: 15, PostShortcode: "ABC1", CreatedAt: now.Add(-10 * time.Hour).Format(time.RFC3339)},
		{ID: "c2", Username: "buyer_1", Text: "Spill link keranjang kuning dong kak, mau checkout!", LikeCount: 4, PostShortcode: "ABC1", CreatedAt: now.Add(-2 * time.Hour).Format(time.RFC3339)},
		{ID: "c3", Username: "curious_1", Text: "Apakah ini aman untuk kulit sensitif?", LikeCount: 2, PostShortcode: "ABC1", CreatedAt: now.Add(-1 * time.Hour).Format(time.RFC3339)},
		{ID: "c4", Username: "happy_fan", Text: "Suka banget, serumnya bikin glowing parah!", LikeCount: 9, PostShortcode: "ABC1", CreatedAt: now.Add(-1 * time.Hour).Format(time.RFC3339)},
		{ID: "c5", Username: "spam_bot", Text: "DM it on @promo_page", LikeCount: 0, PostShortcode: "ABC1"},
	}

	syncRes, err := SyncFromComments(st, "default", comments, "@ourbrand", nil, now)
	if err != nil {
		t.Fatalf("SyncFromComments failed: %v", err)
	}
	if syncRes.SyncedCount != 4 || syncRes.SkippedNoise != 1 {
		t.Fatalf("unexpected sync counts: %+v", syncRes)
	}
	if syncRes.Summary.ReputationRisks != 1 || syncRes.Summary.PotentialCustomers != 1 || syncRes.Summary.UnansweredQuestions != 1 || syncRes.Summary.TestimonialOpps != 1 {
		t.Fatalf("unexpected morning summary breakdown: %+v", syncRes.Summary)
	}
	if syncRes.Summary.OverdueConversations != 1 {
		t.Fatalf("expected 1 overdue conversation, got %d", syncRes.Summary.OverdueConversations)
	}

	items, _ := st.ListInboxItems("default", "open", "all")
	if len(items) != 4 || items[0].CommentID != "c1" {
		t.Fatalf("expected c1 highest priority first, got %+v", items)
	}

	// Generate reply grounded in approved FAQ
	faqs := []store.LibraryItem{
		{Kind: "faq", Title: "Kulit Sensitif", QuestionOrQuote: "aman untuk kulit sensitif", SuggestedCopy: "Aman banget kak, sudah dermatologically tested dan fragrance-free!", ApprovalStatus: "approved"},
	}
	var qItem store.InboxItem
	for _, it := range items {
		if it.CommentID == "c3" {
			qItem = it
		}
	}
	sug, err := GenerateReply(context.Background(), nil, ReplySuggestionRequest{
		Item:         qItem,
		ApprovedFAQs: faqs,
		UseAI:        false,
	})
	if err != nil || !sug.RequiresApproval || !strings.Contains(sug.PrimaryReply, "fragrance-free") {
		t.Fatalf("unexpected reply suggestion: %+v err=%v", sug, err)
	}

	// Save draft, approve, and mark responded
	approved := true
	updated, err := ApplyWorkflowUpdate(st, "default", WorkflowUpdate{
		ID:            qItem.ID,
		Assignee:      "Rina",
		InternalNotes: "Verified with product team",
		DraftReply:    sug.PrimaryReply,
		ApproveReply:  &approved,
		ApprovedBy:    "Agi",
		MarkResponded: true,
	}, now)
	if err != nil {
		t.Fatalf("ApplyWorkflowUpdate failed: %v", err)
	}
	if !updated.ReplyApproved || updated.Status != "resolved" || updated.ResponseTimeSec <= 0 {
		t.Fatalf("unexpected workflow state: %+v", updated)
	}

	sumAfter, _ := ComputeMorningSummary(st, "default", now)
	if sumAfter.ResponseRatePct != 25.0 || sumAfter.AvgResponseTimeSec <= 0 {
		t.Fatalf("expected 25%% response rate and positive avg time, got %+v", sumAfter)
	}
}

func TestInboxPreviewNoWritesAndSkippedReasons(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "preview.db"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	comments := []models.Comment{
		{ID: "k1", Username: "buyer_a", Text: "Spill link keranjang kuning dong kak, mau checkout!", PostShortcode: "A", CreatedAt: now.Add(-2 * time.Hour).Format(time.RFC3339)},
		{ID: "k2", Username: "n1", Text: "", PostShortcode: "A"},
		{ID: "k3", Username: "n2", Text: "🔥🔥", PostShortcode: "A"},
		{ID: "k4", Username: "n3", Text: "@a @b @c", PostShortcode: "A"},
		{ID: "k5", Username: "n4", Text: "DM it on @promo_page", PostShortcode: "A"},
		{ID: "k6", Username: "OURBRAND", Text: "Terima kasih kak!", PostShortcode: "A"},
	}

	info := scope.Info{Kind: scope.KindSnapshots, Explicit: true, SnapshotIDs: []string{"s1"}, SnapshotCount: 1, Summary: "Selected scope", CollectedFrom: "2026-12-20T00:00:00Z", CollectedTo: "2026-12-20T01:00:00Z"}
	prev, err := PreviewSync(st, "default", comments, "@ourbrand", nil, now, &info)
	if err != nil {
		t.Fatalf("PreviewSync failed: %v", err)
	}
	if prev.TotalComments != 6 || prev.CandidateConversations != 1 || prev.NewCount != 1 || prev.ExistingCount != 0 {
		t.Fatalf("unexpected preview counts: %+v", prev)
	}
	if prev.SkippedNoise != 4 || prev.BrandOwnSkipped != 1 {
		t.Fatalf("unexpected skipped counts: %+v", prev)
	}
	if prev.SkippedReasons["empty"] != 1 || prev.SkippedReasons["emoji_only"] != 1 || prev.SkippedReasons["tag_only"] != 1 || prev.SkippedReasons["spam"] != 1 {
		t.Fatalf("unexpected skipped reasons: %+v", prev.SkippedReasons)
	}
	if prev.ScopeWarning == "" || prev.SourceNote == "" {
		t.Fatalf("expected scope warning and source note: %+v", prev)
	}
	// No DB writes on preview.
	items, err := st.ListInboxItems("default", "all", "all")
	if err != nil || len(items) != 0 {
		t.Fatalf("preview must not write DB, got %d items err=%v", len(items), err)
	}
}

func TestInboxUndoLastImportPreservesExistingAndHumanEdits(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "undo.db"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	first := []models.Comment{
		{ID: "c1", Username: "buyer_1", Text: "Spill link keranjang kuning dong kak, mau checkout!", PostShortcode: "A", CreatedAt: now.Add(-3 * time.Hour).Format(time.RFC3339)},
	}
	res1, err := SyncFromComments(st, "default", first, "@ourbrand", nil, now)
	if err != nil || res1.BatchID == "" || res1.NewCount != 1 {
		t.Fatalf("first sync failed: %+v err=%v", res1, err)
	}
	existing, _ := st.GetInboxItemByComment("default", "c1")
	if existing == nil {
		t.Fatal("expected c1 inbox item")
	}

	// Human edits existing c1.
	approved := true
	if _, err := ApplyWorkflowUpdate(st, "default", WorkflowUpdate{
		ID: existing.ID, Assignee: "Rina", InternalNotes: "VIP", ApproveReply: &approved,
	}, now.Add(time.Minute)); err != nil {
		t.Fatalf("workflow update failed: %v", err)
	}

	// Second sync: updates c1, creates c2 and c3.
	second := []models.Comment{
		{ID: "c1", Username: "buyer_1", Text: "Spill link keranjang kuning dong kak, mau checkout!", LikeCount: 30, PostShortcode: "A", CreatedAt: now.Add(-3 * time.Hour).Format(time.RFC3339)},
		{ID: "c2", Username: "q1", Text: "Apakah ini aman untuk kulit sensitif?", PostShortcode: "A", CreatedAt: now.Add(-2 * time.Hour).Format(time.RFC3339)},
		{ID: "c3", Username: "fan", Text: "Suka banget, serumnya bikin glowing parah!", PostShortcode: "A", CreatedAt: now.Add(-1 * time.Hour).Format(time.RFC3339)},
	}
	res2, err := SyncFromComments(st, "default", second, "@ourbrand", nil, now.Add(2*time.Minute))
	if err != nil || res2.BatchID == "" || res2.NewCount != 2 || res2.UpdatedCount != 1 {
		t.Fatalf("second sync failed: %+v err=%v", res2, err)
	}

	last, err := LastInboxImport(st, "default")
	if err != nil || last == nil || last.ID != res2.BatchID || len(last.CreatedItemIDs) != 2 || len(last.UpdatedItemIDs) != 1 {
		t.Fatalf("unexpected last batch: %+v err=%v", last, err)
	}

	// Human edits one of the newly created items (c2).
	c2, _ := st.GetInboxItemByComment("default", "c2")
	if _, err := ApplyWorkflowUpdate(st, "default", WorkflowUpdate{ID: c2.ID, InternalNotes: "follow up"}, now.Add(3*time.Minute)); err != nil {
		t.Fatalf("edit c2 failed: %v", err)
	}

	undo, err := UndoLastInboxImport(st, "default", now.Add(4*time.Minute))
	if err != nil {
		t.Fatalf("UndoLastInboxImport failed: %v", err)
	}
	if undo.RemovedCount != 1 || undo.KeptEditedCount != 1 || undo.KeptUpdatedCount != 1 {
		t.Fatalf("unexpected undo result: %+v", undo)
	}

	// c3 (untouched, created by batch) removed; c2 (human-edited) kept; c1 (existing, human-edited) kept.
	if it, _ := st.GetInboxItemByComment("default", "c3"); it != nil {
		t.Fatalf("expected c3 removed, got %+v", it)
	}
	keptC2, _ := st.GetInboxItemByComment("default", "c2")
	if keptC2 == nil || keptC2.InternalNotes != "follow up" {
		t.Fatalf("expected human-edited c2 kept, got %+v", keptC2)
	}
	keptC1, _ := st.GetInboxItemByComment("default", "c1")
	if keptC1 == nil || keptC1.Assignee != "Rina" || keptC1.InternalNotes != "VIP" || !keptC1.ReplyApproved {
		t.Fatalf("expected existing c1 and human edits preserved, got %+v", keptC1)
	}

	// Batch marked undone; no further undo offered.
	if again, _ := LastInboxImport(st, "default"); again == nil || again.UndoneAt == "" {
		t.Fatalf("expected last batch marked undone, got %+v", again)
	}
	if _, err := UndoLastInboxImport(st, "default", now.Add(5*time.Minute)); err == nil {
		t.Fatal("expected error when no batch left to undo")
	}
}
