package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/history"
	"github.com/AgiMaulana/discoursa/internal/models"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "toolkit.db"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestDefaultWorkspaceAndIsolation(t *testing.T) {
	st := openTestStore(t)

	wsList, err := st.ListWorkspaces(false)
	if err != nil || len(wsList) != 1 || wsList[0].ID != DefaultWorkspaceID {
		t.Fatalf("expected default workspace at launch, got %+v err=%v", wsList, err)
	}

	clientA, err := st.SaveWorkspace(Workspace{Name: "Client Alpha", BrandHandle: "@alpha"})
	if err != nil {
		t.Fatalf("SaveWorkspace A: %v", err)
	}
	clientB, err := st.SaveWorkspace(Workspace{Name: "Client Beta", BrandHandle: "@beta"})
	if err != nil {
		t.Fatalf("SaveWorkspace B: %v", err)
	}

	// Save snapshots in distinct workspaces and ensure strict isolation
	_, err = st.SaveSnapshotWithComments(Snapshot{
		WorkspaceID: clientA.ID,
		Shortcode:   "POST_A",
		Label:       "Alpha Launch",
	}, []models.Comment{
		{ID: "c1", Username: "u1", UserID: "101", Text: "Love Alpha!"},
	})
	if err != nil {
		t.Fatalf("SaveSnapshot A: %v", err)
	}

	_, err = st.SaveSnapshotWithComments(Snapshot{
		WorkspaceID: clientB.ID,
		Shortcode:   "POST_B",
		Label:       "Beta Launch",
	}, []models.Comment{
		{ID: "c2", Username: "u2", UserID: "202", Text: "Love Beta!"},
	})
	if err != nil {
		t.Fatalf("SaveSnapshot B: %v", err)
	}

	snapsA, _ := st.ListSnapshots(clientA.ID, "")
	snapsB, _ := st.ListSnapshots(clientB.ID, "")
	snapsDef, _ := st.ListSnapshots(DefaultWorkspaceID, "")

	if len(snapsA) != 1 || snapsA[0].Shortcode != "POST_A" {
		t.Fatalf("workspace A snapshots leaked or missing: %+v", snapsA)
	}
	if len(snapsB) != 1 || snapsB[0].Shortcode != "POST_B" {
		t.Fatalf("workspace B snapshots leaked or missing: %+v", snapsB)
	}
	if len(snapsDef) != 0 {
		t.Fatalf("default workspace should not see client records, got %d", len(snapsDef))
	}

	// Cross-workspace snapshot read must fail
	if _, err := st.GetSnapshot(clientA.ID, snapsB[0].ID); err == nil {
		t.Fatalf("expected cross-workspace GetSnapshot to fail")
	}

	// Deleting default workspace must fail; deleting client B succeeds and cascades
	if err := st.DeleteWorkspace(DefaultWorkspaceID); err == nil {
		t.Fatalf("expected deleting default workspace to be forbidden")
	}
	if err := st.DeleteWorkspace(clientB.ID); err != nil {
		t.Fatalf("DeleteWorkspace B: %v", err)
	}
	snapsBAfter, _ := st.ListSnapshots(clientB.ID, "")
	if len(snapsBAfter) != 0 {
		t.Fatalf("expected client B snapshots cascaded on delete, got %d", len(snapsBAfter))
	}
}

func TestLegacyMigrationIdempotenceAndCorruptionTolerance(t *testing.T) {
	legacyDir := t.TempDir()
	hStore := history.NewStore(legacyDir)

	_, err := hStore.SavePostSnapshot(&models.ScrapeResult{
		Shortcode: "ABC111",
		PostURL:   "https://www.instagram.com/p/ABC111/",
		Comments: []models.Comment{
			{ID: "1", Username: "alice", UserID: "10", Text: "Great post!"},
			{ID: "2", Username: "bob", UserID: "20", Text: "How much?"},
		},
	}, []string{"/tmp/out.xlsx"})
	if err != nil {
		t.Fatalf("SavePostSnapshot: %v", err)
	}

	_, err = hStore.SaveCampaignSnapshot(&exporter.CampaignResult{
		CampaignName: "Q4 Launch",
		Posts: []exporter.PostSummary{
			{Shortcode: "P1", PostURL: "https://www.instagram.com/p/P1/", ScrapedCount: 1},
		},
		CombinedComments: []models.Comment{
			{ID: "3", Username: "carol", UserID: "30", Text: "Where to buy?", PostShortcode: "P1"},
		},
	}, nil)
	if err != nil {
		t.Fatalf("SaveCampaignSnapshot: %v", err)
	}

	if _, err := hStore.SaveTriageItem("ABC111", "2", history.TriageItem{Tag: "lead", Note: "Reply via DM"}); err != nil {
		t.Fatalf("SaveTriageItem: %v", err)
	}

	// Add a corrupt triage JSON file to verify migration reports skipped files gracefully
	if err := os.WriteFile(filepath.Join(legacyDir, "triage", "corrupt.json"), []byte("{not-json"), 0o600); err != nil {
		t.Fatalf("write corrupt triage: %v", err)
	}

	st := openTestStore(t)

	// First migration run
	rep1, err := st.MigrateLegacyHistory(legacyDir)
	if err != nil {
		t.Fatalf("MigrateLegacyHistory 1: %v", err)
	}
	if rep1.ImportedSnapshots != 2 || rep1.ImportedTriage != 1 {
		t.Fatalf("unexpected migration report 1: %+v", rep1)
	}
	if len(rep1.SkippedFiles) != 1 {
		t.Fatalf("expected 1 skipped corrupt file, got %+v", rep1.SkippedFiles)
	}

	// Originals must remain untouched
	legacyEntries, err := hStore.ListEntries()
	if err != nil || len(legacyEntries) != 2 {
		t.Fatalf("legacy originals must not be deleted: %+v err=%v", legacyEntries, err)
	}

	// Second migration run must be completely idempotent
	rep2, err := st.MigrateLegacyHistory(legacyDir)
	if err != nil {
		t.Fatalf("MigrateLegacyHistory 2: %v", err)
	}
	if rep2.ImportedSnapshots != 0 || rep2.ImportedTriage != 0 || rep2.AlreadyMigrated != 3 {
		t.Fatalf("expected idempotent rerun, got %+v", rep2)
	}

	snaps, _ := st.ListSnapshots(DefaultWorkspaceID, "")
	if len(snaps) != 2 {
		t.Fatalf("expected 2 migrated snapshots, got %d", len(snaps))
	}
	triage, _ := st.GetTriage(DefaultWorkspaceID, "ABC111")
	if triage["2"].Tag != "lead" || triage["2"].Note != "Reply via DM" {
		t.Fatalf("triage migration mismatch: %+v", triage)
	}
}

func TestLoadDeduplicatedCommentsAvoidsDoubleCounting(t *testing.T) {
	st := openTestStore(t)

	s1, err := st.SaveSnapshotWithComments(Snapshot{
		Shortcode:   "POST1",
		Label:       "Run 1",
		CollectedAt: "2026-10-01T10:00:00Z",
	}, []models.Comment{
		{ID: "c1", Username: "u1", UserID: "1", Text: "First", LikeCount: 2, PostShortcode: "POST1"},
		{ID: "c2", Username: "u2", UserID: "2", Text: "Second", LikeCount: 1, PostShortcode: "POST1"},
	})
	if err != nil {
		t.Fatalf("save s1: %v", err)
	}
	s2, err := st.SaveSnapshotWithComments(Snapshot{
		Shortcode:   "POST1",
		Label:       "Run 2",
		CollectedAt: "2026-10-02T10:00:00Z",
	}, []models.Comment{
		{ID: "c1", Username: "u1", UserID: "1", Text: "First", LikeCount: 10, PostShortcode: "POST1"},
		{ID: "c2", Username: "u2", UserID: "2", Text: "Second", LikeCount: 5, PostShortcode: "POST1"},
		{ID: "c3", Username: "u3", UserID: "3", Text: "Third", LikeCount: 3, PostShortcode: "POST1"},
	})
	if err != nil {
		t.Fatalf("save s2: %v", err)
	}

	comments, snaps, err := st.LoadDeduplicatedComments(DefaultWorkspaceID, []string{s1.ID, s2.ID})
	if err != nil {
		t.Fatalf("LoadDeduplicatedComments: %v", err)
	}
	if len(snaps) != 2 {
		t.Fatalf("expected 2 snapshots, got %d", len(snaps))
	}
	if len(comments) != 3 {
		t.Fatalf("expected 3 deduplicated comments (no double counting), got %d", len(comments))
	}
	// Latest observation for c1 must carry LikeCount == 10
	for _, c := range comments {
		if c.ID == "c1" && c.LikeCount != 10 {
			t.Fatalf("expected latest like_count=10 for c1, got %d", c.LikeCount)
		}
	}
}

func TestEntitiesCRUDAndWatchLease(t *testing.T) {
	st := openTestStore(t)

	// Datasets
	ds, err := st.SaveDataset(Dataset{
		Name:        "October Reels",
		SnapshotIDs: []string{"s1", "s2"},
		Provenance:  "collected",
	})
	if err != nil || ds.ID == "" {
		t.Fatalf("SaveDataset: %+v err=%v", ds, err)
	}
	loadedDS, err := st.GetDataset(DefaultWorkspaceID, ds.ID)
	if err != nil || len(loadedDS.SnapshotIDs) != 2 {
		t.Fatalf("GetDataset: %+v err=%v", loadedDS, err)
	}

	// Leads status history
	lead, err := st.SaveLead(LeadRecord{
		CommentID: "c99",
		Username:  "buyer1",
		Status:    "new",
		OwnerNote: "Asked price",
	})
	if err != nil || len(lead.History) != 1 {
		t.Fatalf("SaveLead 1: %+v err=%v", lead, err)
	}
	lead2, err := st.SaveLead(LeadRecord{
		CommentID: "c99",
		Username:  "buyer1",
		Status:    "follow_up",
		OwnerNote: "Sent DM",
	})
	if err != nil || len(lead2.History) != 2 {
		t.Fatalf("SaveLead 2: %+v err=%v", lead2, err)
	}

	// Watch rule claim & alert dedup
	w, err := st.SaveWatchRule(WatchRule{
		Name:             "Launch Post Watch",
		TargetShortcodes: []string{"ABC123"},
		IntervalMinutes:  30,
		Enabled:          true,
		NextDueAt:        "2026-10-01T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("SaveWatchRule: %v", err)
	}
	claimed, err := st.ClaimDueWatches("2026-10-01T01:00:00Z", "worker-1", "2026-10-01T01:15:00Z", 5)
	if err != nil || len(claimed) != 1 || claimed[0].ID != w.ID {
		t.Fatalf("ClaimDueWatches 1: %+v err=%v", claimed, err)
	}
	// Second claim while lease active must return 0
	claimed2, err := st.ClaimDueWatches("2026-10-01T01:05:00Z", "worker-2", "2026-10-01T01:20:00Z", 5)
	if err != nil || len(claimed2) != 0 {
		t.Fatalf("ClaimDueWatches while leased should be empty, got %+v err=%v", claimed2, err)
	}
	// After lease expiry, worker-2 can reclaim
	claimed3, err := st.ClaimDueWatches("2026-10-01T01:16:00Z", "worker-2", "2026-10-01T01:30:00Z", 5)
	if err != nil || len(claimed3) != 1 {
		t.Fatalf("ClaimDueWatches after expiry should reclaim, got %+v err=%v", claimed3, err)
	}

	// Alert deduplication by event_key
	a1, created1, err := st.CreateAlertIfNew(AlertRecord{
		WatchID:       w.ID,
		EventKey:      w.ID + ":snap2:risk",
		RuleType:      "risk_spike",
		Title:         "Risk spike",
		ObservedCount: 5,
	})
	if err != nil || !created1 || a1 == nil {
		t.Fatalf("CreateAlertIfNew 1 failed: a=%+v created=%v err=%v", a1, created1, err)
	}
	_, created2, err := st.CreateAlertIfNew(AlertRecord{
		WatchID:       w.ID,
		EventKey:      w.ID + ":snap2:risk",
		RuleType:      "risk_spike",
		Title:         "Risk spike",
		ObservedCount: 5,
	})
	if err != nil || created2 {
		t.Fatalf("CreateAlertIfNew duplicate should be suppressed: created=%v err=%v", created2, err)
	}
}

func TestClearWorkspaceDataAndDeleteByLegacyHistoryID(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "toolkit.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	otherWS, err := st.SaveWorkspace(Workspace{Name: "Other Brand"})
	if err != nil {
		t.Fatalf("SaveWorkspace: %v", err)
	}

	// Save AI policy in default workspace (must be preserved by ClearWorkspaceData)
	if _, err := st.SaveAIPolicy(WorkspaceAIPolicy{
		WorkspaceID:         DefaultWorkspaceID,
		LocalOnly:           true,
		AnonymizeBeforeSend: true,
	}); err != nil {
		t.Fatalf("SaveWorkspaceAIPolicy: %v", err)
	}

	// Seed snapshots + comments in both default and otherWS
	if _, err := st.SaveSnapshotWithComments(Snapshot{
		WorkspaceID:     DefaultWorkspaceID,
		SourceType:      "api",
		Shortcode:       "DEF1",
		LegacyHistoryID: "hist-def-1",
	}, []models.Comment{{ID: "c1", Username: "u1", Text: "hello"}}); err != nil {
		t.Fatalf("SaveSnapshotWithComments default 1: %v", err)
	}
	if _, err := st.SaveSnapshotWithComments(Snapshot{
		WorkspaceID:     DefaultWorkspaceID,
		SourceType:      "api",
		Shortcode:       "DEF2",
		LegacyHistoryID: "hist-def-2",
	}, []models.Comment{{ID: "c2", Username: "u2", Text: "world"}}); err != nil {
		t.Fatalf("SaveSnapshotWithComments default 2: %v", err)
	}
	if _, err := st.SaveSnapshotWithComments(Snapshot{
		WorkspaceID: otherWS.ID,
		SourceType:  "api",
		Shortcode:   "OTH1",
	}, []models.Comment{{ID: "c3", Username: "u3", Text: "keep me"}}); err != nil {
		t.Fatalf("SaveSnapshotWithComments other: %v", err)
	}

	// Delete a single snapshot by legacy history ID
	if err := st.DeleteSnapshotByLegacyHistoryID(DefaultWorkspaceID, "hist-def-1"); err != nil {
		t.Fatalf("DeleteSnapshotByLegacyHistoryID: %v", err)
	}
	snapsDef, err := st.ListSnapshots(DefaultWorkspaceID, "")
	if err != nil || len(snapsDef) != 1 || snapsDef[0].Shortcode != "DEF2" {
		t.Fatalf("expected 1 snapshot (DEF2) left after legacy delete, got %+v err=%v", snapsDef, err)
	}

	// Clear default workspace data
	if err := st.ClearWorkspaceData(DefaultWorkspaceID); err != nil {
		t.Fatalf("ClearWorkspaceData: %v", err)
	}
	snapsAfter, err := st.ListSnapshots(DefaultWorkspaceID, "")
	if err != nil || len(snapsAfter) != 0 {
		t.Fatalf("expected 0 snapshots in default after clear, got %d err=%v", len(snapsAfter), err)
	}

	// Default workspace & its AI policy must still exist
	if ws, err := st.GetWorkspace(DefaultWorkspaceID); err != nil || ws == nil {
		t.Fatalf("default workspace should still exist: %v", err)
	}
	if pol, err := st.GetAIPolicy(DefaultWorkspaceID); err != nil || !pol.LocalOnly {
		t.Fatalf("default workspace AI policy should be preserved: pol=%+v err=%v", pol, err)
	}

	// Other workspace's data must be untouched
	snapsOther, err := st.ListSnapshots(otherWS.ID, "")
	if err != nil || len(snapsOther) != 1 || snapsOther[0].Shortcode != "OTH1" {
		t.Fatalf("expected other workspace snapshot untouched, got %+v err=%v", snapsOther, err)
	}
}
