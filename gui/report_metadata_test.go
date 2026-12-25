package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/insights"
)

func TestReportPreviewCarriesScopeFreshnessSampleAndAnonymization(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.dbPath = filepath.Join(tmp, "report_meta.db")
	app.aiConfigStore = insights.NewFileOnlyConfigStore(tmp)
	t.Cleanup(func() {
		if app.dbStore != nil {
			_ = app.dbStore.Close()
		}
	})

	csvPath := filepath.Join(tmp, "comments.csv")
	_ = os.WriteFile(csvPath, []byte("id,user_id,username,text,like_count,post_shortcode\n"+
		"c1,10,real_handle,Harga berapa kak? Mau beli!,12,POST_META\n"+
		"c2,20,other_handle,Love this serum banget!,8,POST_META\n"), 0o600)
	imp, err := app.CommitCommentImport(csvPath, importer.CommentImportOptions{Label: "Meta Creator"})
	if err != nil || imp.Snapshot == nil {
		t.Fatalf("import: %v", err)
	}

	rep, err := app.BuildReportPreview(BuildReportRequest{
		ReportType:  "campaign_recap",
		Title:       "Meta Scope Report",
		Subtitle:    "Dec 2026",
		SnapshotIDs: []string{imp.Snapshot.ID},
		Anonymize:   true,
	})
	if err != nil {
		t.Fatalf("BuildReportPreview: %v", err)
	}
	if rep.Title != "Meta Scope Report" || rep.Subtitle != "Dec 2026" {
		t.Fatalf("editable title/subtitle not carried: title=%q subtitle=%q", rep.Title, rep.Subtitle)
	}
	if rep.Scope == nil || rep.Scope.CollectedFrom == "" || rep.Scope.CollectedTo == "" {
		t.Fatalf("scope freshness dates missing: %+v", rep.Scope)
	}
	if !rep.Anonymized {
		t.Fatalf("anonymization flag not carried")
	}

	var method strings.Builder
	for _, m := range rep.CoverageMethodology {
		method.WriteString(m)
		method.WriteByte('\n')
	}
	for _, needle := range []string{
		"Scope: ",
		"Collection Freshness: snapshots collected " + rep.Scope.CollectedFrom,
		"Sample Size: 2 observed comments",
		"identified commenters",
		"heuristic intent comments",
		"Privacy Mode: Anonymized",
	} {
		if !strings.Contains(method.String(), needle) {
			t.Errorf("coverage methodology missing %q:\n%s", needle, method.String())
		}
	}
	for _, q := range rep.Quotes {
		if strings.Contains(q.Author, "real_handle") || strings.Contains(q.Text, "real_handle") || strings.Contains(q.Text, "other_handle") {
			t.Fatalf("anonymized report leaked handle in quote: %+v", q)
		}
	}
}
