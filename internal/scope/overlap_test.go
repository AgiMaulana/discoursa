package scope

import (
	"strings"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func snap(id, label, sc, at string) store.Snapshot {
	return store.Snapshot{ID: id, Label: label, Shortcode: sc, CollectedAt: at}
}

func cmt(id, sc string) models.Comment {
	return models.Comment{ID: id, PostShortcode: sc, Username: "u" + id, Text: "text " + id}
}

func TestDetectOverlapsIdenticalSubsetAndDisjointSamePost(t *testing.T) {
	snaps := []store.Snapshot{
		snap("a", "Nike Import", "NIKE1", "2026-12-10T10:00:00Z"),
		snap("b", "LEGACY_MIGRATION", "NIKE1", "2026-12-10T10:00:00Z"),
		snap("c", "Nike Smaller", "NIKE1", "2026-12-09T10:00:00Z"),
		snap("d", "Nike Newer Burst", "NIKE1", "2026-12-11T10:00:00Z"),
	}
	by := map[string][]models.Comment{
		"a": {cmt("1", "NIKE1"), cmt("2", "NIKE1"), cmt("3", "NIKE1")},
		"b": {cmt("1", "NIKE1"), cmt("2", "NIKE1"), cmt("3", "NIKE1")},
		"c": {cmt("1", "NIKE1"), cmt("2", "NIKE1")},
		"d": {cmt("9", "NIKE1")},
	}
	ws := DetectOverlaps(snaps, by)
	var identical, subset, samePost int
	for _, w := range ws {
		if w.PostShortcode != "NIKE1" {
			t.Fatalf("unexpected post: %+v", w)
		}
		switch w.Kind {
		case OverlapIdentical:
			identical++
			if !w.LikelyDuplicate {
				t.Fatalf("identical pair must be likely duplicate: %+v", w)
			}
		case OverlapSubset:
			subset++
		case OverlapSamePost:
			samePost++
			if w.SharedCount != 0 {
				t.Fatalf("disjoint same-post pair shared comments: %+v", w)
			}
		}
	}
	if identical != 1 || subset < 2 || samePost < 1 {
		t.Fatalf("unexpected warnings: identical=%d subset=%d samePost=%d all=%+v", identical, subset, samePost, ws)
	}
	for _, w := range ws {
		if !strings.Contains(w.Message, "NIKE1") {
			t.Fatalf("message must name affected post: %q", w.Message)
		}
	}
}

func TestDetectOverlapsIgnoresUnrelatedPosts(t *testing.T) {
	snaps := []store.Snapshot{snap("a", "A", "POST_A", "t1"), snap("b", "B", "POST_B", "t2")}
	by := map[string][]models.Comment{"a": {cmt("1", "POST_A")}, "b": {cmt("2", "POST_B")}}
	if ws := DetectOverlaps(snaps, by); len(ws) != 0 {
		t.Fatalf("unrelated posts flagged: %+v", ws)
	}
}

func TestDeduplicateSelectionKeepsNewestOrLargest(t *testing.T) {
	snaps := []store.Snapshot{
		snap("old", "Old", "P", "2026-12-09T10:00:00Z"),
		snap("new", "New", "P", "2026-12-11T10:00:00Z"),
	}
	by := map[string][]models.Comment{
		"old": {cmt("1", "P"), cmt("2", "P")},
		"new": {cmt("1", "P"), cmt("2", "P")},
	}
	kept, excluded := DeduplicateSelection(snaps, by)
	if len(kept) != 1 || kept[0] != "new" || len(excluded) != 1 || excluded[0] != "old" {
		t.Fatalf("expected newest kept, old excluded; kept=%v excluded=%v", kept, excluded)
	}
}

func TestBaselineWarning(t *testing.T) {
	curSnaps := []store.Snapshot{snap("a", "Nike Dec 22", "NIKE1", "2026-12-22T10:00:00Z")}
	curComments := []models.Comment{cmt("1", "NIKE1"), cmt("2", "NIKE1")}
	curBy := map[string][]models.Comment{"a": curComments}

	// Same post selected as baseline -> unsuitable.
	if w := BaselineWarning(curSnaps, []store.Snapshot{snap("b", "Nike Dec 11", "NIKE1", "2026-12-11T10:00:00Z")}, curComments, curBy, map[string][]models.Comment{"b": {cmt("1", "NIKE1")}}); w == "" {
		t.Fatalf("same-post baseline not flagged")
	}
	// Distinct post, disjoint comments -> OK.
	if w := BaselineWarning(curSnaps, []store.Snapshot{snap("c", "Prior Ad", "AD_OLD", "2026-12-01T10:00:00Z")}, curComments, curBy, map[string][]models.Comment{"c": {cmt("9", "AD_OLD")}}); w != "" {
		t.Fatalf("distinct baseline wrongly flagged: %q", w)
	}
}
