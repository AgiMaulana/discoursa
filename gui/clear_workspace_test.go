package main

import (
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/history"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestClearWorkspaceAndDeleteHistorySanity(t *testing.T) {
	tmp := t.TempDir()
	hs := history.NewStore(tmp)
	a := NewApp()
	a.dbPath = filepath.Join(tmp, "toolkit.db")
	a.historyStore = hs
	t.Cleanup(func() {
		if a.dbStore != nil {
			_ = a.dbStore.Close()
		}
	})
	st, err := a.toolkitStore()
	if err != nil {
		t.Fatalf("toolkitStore: %v", err)
	}

	// Seed a history snapshot and persist into default workspace
	res := &models.ScrapeResult{
		PostURL:   "https://www.instagram.com/p/SANITY01/",
		Shortcode: "SANITY01",
		Comments: []models.Comment{
			{ID: "c1", Username: "alice", Text: "Harga berapa kak?"},
		},
	}
	entry, err := hs.SavePostSnapshot(res, nil)
	if err != nil {
		t.Fatalf("SavePostSnapshot: %v", err)
	}
	if _, err := st.SaveSnapshotWithComments(store.Snapshot{
		WorkspaceID:     store.DefaultWorkspaceID,
		SourceType:      "api",
		Shortcode:       "SANITY01",
		LegacyHistoryID: entry.ID,
	}, res.Comments); err != nil {
		t.Fatalf("SaveSnapshotWithComments: %v", err)
	}

	// Preserve AI policy
	if _, err := st.SaveAIPolicy(store.WorkspaceAIPolicy{
		WorkspaceID:         store.DefaultWorkspaceID,
		LocalOnly:           true,
		AnonymizeBeforeSend: true,
	}); err != nil {
		t.Fatalf("SaveAIPolicy: %v", err)
	}

	// 1. DeleteHistoryEntry removes both history entry and linked toolkit.db snapshot
	if err := a.DeleteHistoryEntry(entry.ID); err != nil {
		t.Fatalf("DeleteHistoryEntry: %v", err)
	}
	entries, err := a.ListHistory()
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected 0 history entries after delete, got %d err=%v", len(entries), err)
	}
	snaps, err := st.ListSnapshots(store.DefaultWorkspaceID, "")
	if err != nil || len(snaps) != 0 {
		t.Fatalf("expected 0 snapshots after DeleteHistoryEntry, got %d err=%v", len(snaps), err)
	}

	// 2. Re-seed history + snapshot, then ClearActiveWorkspaceData wipes both
	entry2, err := hs.SavePostSnapshot(res, nil)
	if err != nil {
		t.Fatalf("SavePostSnapshot 2: %v", err)
	}
	if _, err := st.SaveSnapshotWithComments(store.Snapshot{
		WorkspaceID:     store.DefaultWorkspaceID,
		SourceType:      "api",
		Shortcode:       "SANITY02",
		LegacyHistoryID: entry2.ID,
	}, res.Comments); err != nil {
		t.Fatalf("SaveSnapshotWithComments 2: %v", err)
	}

	if err := a.ClearActiveWorkspaceData(); err != nil {
		t.Fatalf("ClearActiveWorkspaceData: %v", err)
	}

	entriesAfter, err := a.ListHistory()
	if err != nil || len(entriesAfter) != 0 {
		t.Fatalf("expected 0 history entries after clear, got %d err=%v", len(entriesAfter), err)
	}
	snapsAfter, err := st.ListSnapshots(store.DefaultWorkspaceID, "")
	if err != nil || len(snapsAfter) != 0 {
		t.Fatalf("expected 0 snapshots after clear, got %d err=%v", len(snapsAfter), err)
	}
	if pol, err := st.GetAIPolicy(store.DefaultWorkspaceID); err != nil || !pol.LocalOnly {
		t.Fatalf("expected AI policy preserved after clear, got %+v err=%v", pol, err)
	}
}
