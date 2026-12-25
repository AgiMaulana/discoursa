package importer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/store"
)

func openImportTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "import.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestCommentImportPreviewCommitAndIdempotence(t *testing.T) {
	st := openImportTestStore(t)
	tmp := t.TempDir()
	csvPath := filepath.Join(tmp, "mapped_comments.csv")

	content := "comment_id,handle,comment_text,date,likes,post_url\n" +
		"c1,alice,How much is this?,2026-10-01 12:30:00,5,https://www.instagram.com/reel/REEL01/\n" +
		"c1,alice,Duplicate ID row,2026-10-01 12:30:00,5,https://www.instagram.com/reel/REEL01/\n" +
		",bob,Missing ID and unknown date,not-a-date,2,https://www.instagram.com/reel/REEL01/\n" +
		"c3,carol,,2026-10-02,1,https://www.instagram.com/reel/REEL01/\n" +
		"c4,dave,Bad like count,2026-10-02,-5,https://www.instagram.com/reel/REEL01/\n" +
		",eve,Missing ID same text as bob?,2026-10-03,0,https://www.instagram.com/reel/REEL01/\n"

	if err := os.WriteFile(csvPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	preview, err := PreviewCommentImport(st, csvPath, CommentImportOptions{
		WorkspaceID: store.DefaultWorkspaceID,
		Label:       "October Reel Import",
	})
	if err != nil {
		t.Fatalf("PreviewCommentImport: %v", err)
	}
	if preview.TotalRows != 6 {
		t.Fatalf("expected 6 total rows, got %d", preview.TotalRows)
	}
	if preview.AcceptedRows != 3 {
		t.Fatalf("expected 3 accepted rows (c1, bob, eve), got %d (issues=%+v)", preview.AcceptedRows, preview.Issues)
	}
	if preview.DuplicateRows != 1 || preview.InvalidRows != 2 {
		t.Fatalf("expected 1 dup and 2 invalid, got dup=%d invalid=%d", preview.DuplicateRows, preview.InvalidRows)
	}
	if preview.MissingIDCount != 2 || preview.UnknownDateCount != 1 {
		t.Fatalf("expected missingID=2 unknownDate=1, got %d / %d", preview.MissingIDCount, preview.UnknownDateCount)
	}

	// Commit import
	res1, err := CommitCommentImport(st, csvPath, CommentImportOptions{
		WorkspaceID:  store.DefaultWorkspaceID,
		Label:        "October Reel Import",
		CreatorLabel: "@creator_a",
	})
	if err != nil || res1.Snapshot == nil || res1.Snapshot.CollectedCount != 3 {
		t.Fatalf("CommitCommentImport 1 failed: %+v err=%v", res1, err)
	}

	// Re-importing the exact same file must be idempotent without double counting
	res2, err := CommitCommentImport(st, csvPath, CommentImportOptions{
		WorkspaceID: store.DefaultWorkspaceID,
		Label:       "October Reel Import",
	})
	if err != nil || !res2.Deduplicated || res2.Snapshot.ID != res1.Snapshot.ID {
		t.Fatalf("expected deduplicated idempotent re-import, got %+v err=%v", res2, err)
	}
	snaps, _ := st.ListSnapshots(store.DefaultWorkspaceID, "")
	if len(snaps) != 1 {
		t.Fatalf("expected 1 snapshot after re-import, got %d", len(snaps))
	}
}

func TestBusinessMetricsImportValidationMixedCurrencyAndSecretsGuard(t *testing.T) {
	st := openImportTestStore(t)
	tmp := t.TempDir()

	// Seed one known creator to test matched vs unmatched detection
	_, _ = st.SaveCreator(store.Creator{
		WorkspaceID:  store.DefaultWorkspaceID,
		Handle:       "kol_ani",
		DisplayLabel: "KOL Ani",
		Role:         "creator",
	})

	metricsCSV := filepath.Join(tmp, "fees.csv")
	content := "creator,collaboration_id,metric_name,value,currency,period_start,period_end\n" +
		"@kol_ani,deal_1,collaboration_fee,Rp8.000.000,IDR,2026-10-01,2026-10-31\n" +
		"@unknown_kol,deal_2,collaboration_fee,$500,USD,2026-10-01,2026-10-31\n" +
		"@kol_ani,deal_3,spend,-100,IDR,2026-10-01,2026-10-31\n"
	if err := os.WriteFile(metricsCSV, []byte(content), 0o600); err != nil {
		t.Fatalf("write metrics csv: %v", err)
	}

	preview, err := PreviewBusinessMetricsImport(st, metricsCSV, BusinessMetricImportOptions{
		WorkspaceID:     store.DefaultWorkspaceID,
		ReplaceExisting: true,
	})
	if err != nil {
		t.Fatalf("PreviewBusinessMetricsImport: %v", err)
	}
	if preview.AcceptedRows != 2 || preview.InvalidRows != 1 {
		t.Fatalf("expected 2 accepted, 1 invalid (negative), got accepted=%d invalid=%d", preview.AcceptedRows, preview.InvalidRows)
	}
	if len(preview.CurrenciesFound) != 2 {
		t.Fatalf("expected 2 currencies (IDR, USD), got %+v", preview.CurrenciesFound)
	}
	if len(preview.UnmatchedCreators) != 1 || preview.UnmatchedCreators[0] != "@unknown_kol" {
		t.Fatalf("expected 1 unmatched creator @unknown_kol, got %+v", preview.UnmatchedCreators)
	}

	commit1, err := CommitBusinessMetricsImport(st, metricsCSV, BusinessMetricImportOptions{
		WorkspaceID:     store.DefaultWorkspaceID,
		ReplaceExisting: true,
	})
	if err != nil || commit1.ImportedCount != 2 {
		t.Fatalf("CommitBusinessMetricsImport 1 failed: %+v err=%v", commit1, err)
	}
	// ReplaceExisting avoids duplicate invoices on re-import
	commit2, err := CommitBusinessMetricsImport(st, metricsCSV, BusinessMetricImportOptions{
		WorkspaceID:     store.DefaultWorkspaceID,
		ReplaceExisting: true,
	})
	if err != nil || commit2.ImportedCount != 2 {
		t.Fatalf("CommitBusinessMetricsImport 2 failed: %+v err=%v", commit2, err)
	}
	saved, _ := st.ListBusinessMetrics(store.DefaultWorkspaceID, "")
	if len(saved) != 2 {
		t.Fatalf("expected 2 metrics after idempotent replace, got %d", len(saved))
	}

	// Secret column guard
	badCSV := filepath.Join(tmp, "bad.csv")
	_ = os.WriteFile(badCSV, []byte("creator,api_key,metric_name,value\na,sk-123,spend,100\n"), 0o600)
	if _, err := PreviewBusinessMetricsImport(st, badCSV, BusinessMetricImportOptions{WorkspaceID: store.DefaultWorkspaceID}); err == nil {
		t.Fatalf("expected secret column spreadsheet to be rejected")
	}
}
