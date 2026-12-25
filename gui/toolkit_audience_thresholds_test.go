package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAudienceThresholdsMetadataAndZeroNotProof(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.dbPath = filepath.Join(tmp, "thr.db")
	t.Cleanup(func() {
		if app.dbStore != nil {
			_ = app.dbStore.Close()
		}
	})

	csv := filepath.Join(tmp, "tiny.csv")
	_ = os.WriteFile(csv, []byte("id,user_id,username,text,like_count,post_shortcode\n"+
		"c1,1,u1,Love this serum!,5,P1\n"+
		"c2,2,u2,Amazing!,4,P1\n"), 0o600)
	res, err := app.CommitCommentImport(csv, importerOpts("Tiny"))
	if err != nil || res.Snapshot == nil {
		t.Fatalf("import: %v", err)
	}

	// Zero/omitted thresholds must report the effective defaults actually used (1, 2).
	aud, err := app.AnalyzeAudience(AudienceAnalysisRequest{CurrentSnapshotIDs: []string{res.Snapshot.ID}})
	if err != nil {
		t.Fatalf("AnalyzeAudience: %v", err)
	}
	th := aud.Thresholds
	if th.MinAdvocatePosts != 1 || th.MinAdvocateComments != 2 {
		t.Fatalf("expected effective defaults (1,2), got (%d,%d)", th.MinAdvocatePosts, th.MinAdvocateComments)
	}
	if th.SampleComments != 2 || th.SamplePosts != 1 || !th.SampleSufficient {
		t.Fatalf("sample metadata wrong: %+v", th)
	}
	if len(aud.Advocates) != 0 || th.AdvocateStatus != "zero_at_current_rules" {
		t.Fatalf("expected zero at current rules, got status=%q advocates=%d", th.AdvocateStatus, len(aud.Advocates))
	}
	if !strings.Contains(th.AdvocateStatusNote, "not proof") {
		t.Fatalf("zero-at-threshold must not read as proof: %q", th.AdvocateStatusNote)
	}
	for _, key := range []string{"substantive", "unique_commenter", "advocate"} {
		if strings.TrimSpace(th.Definitions[key]) == "" {
			t.Fatalf("missing definition for %q", key)
		}
	}

	// Explicitly high comment threshold that sample cannot meet -> insufficient_evidence, not a true zero.
	aud2, err := app.AnalyzeAudience(AudienceAnalysisRequest{
		CurrentSnapshotIDs: []string{res.Snapshot.ID},
		MinAdvPosts:        3,
		MinAdvComments:     5,
	})
	if err != nil {
		t.Fatalf("AnalyzeAudience 2: %v", err)
	}
	if aud2.Thresholds.MinAdvocatePosts != 3 || aud2.Thresholds.MinAdvocateComments != 5 {
		t.Fatalf("requested thresholds not reflected: %+v", aud2.Thresholds)
	}
	if aud2.Thresholds.SampleSufficient || aud2.Thresholds.AdvocateStatus != "insufficient_evidence" {
		t.Fatalf("tiny sample under high threshold must be insufficient_evidence: %+v", aud2.Thresholds)
	}
	if !strings.Contains(aud2.Thresholds.AdvocateStatusNote, "not proof") {
		t.Fatalf("insufficient-evidence note must not read as proof: %q", aud2.Thresholds.AdvocateStatusNote)
	}
}
