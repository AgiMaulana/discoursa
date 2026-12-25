package scope

import (
	"strings"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestBuildCountsAndDates(t *testing.T) {
	snaps := []store.Snapshot{
		{ID: "s1", Shortcode: "AAA", CollectedAt: "2026-12-01T10:00:00Z"},
		{ID: "s2", Shortcode: "BBB", CollectedAt: "2026-12-02T09:00:00Z"},
	}
	comments := []models.Comment{
		{ID: "c1", PostShortcode: "AAA", CreatedAt: "2026-11-20T08:00:00Z"},
		{ID: "c2", PostShortcode: "BBB", CreatedAt: "2026-11-25T08:00:00Z"},
		{ID: "c3", PostShortcode: "BBB", CreatedAt: "not-a-date"},
	}
	info := Build(KindSnapshots, true, snaps, comments)
	if info.Kind != KindSnapshots || !info.Explicit {
		t.Fatalf("unexpected kind/explicit: %+v", info)
	}
	if info.SnapshotCount != 2 || info.PostCount != 2 || info.CommentCount != 3 {
		t.Fatalf("unexpected counts: %+v", info)
	}
	if info.DateFrom != "2026-11-20" || info.DateTo != "2026-11-25" {
		t.Fatalf("unexpected date range: %q → %q", info.DateFrom, info.DateTo)
	}
	if info.CollectedFrom != snaps[0].CollectedAt || info.CollectedTo != snaps[1].CollectedAt {
		t.Fatalf("unexpected collected range: %q → %q", info.CollectedFrom, info.CollectedTo)
	}
	if !strings.Contains(info.Summary, "2 snapshots") || !strings.Contains(info.Summary, "3 comments") {
		t.Fatalf("summary missing scope facts: %q", info.Summary)
	}
}

func TestBuildWorkspaceWideWarns(t *testing.T) {
	info := Build(KindWorkspace, false, nil, nil)
	if info.Explicit {
		t.Fatalf("workspace-wide fallback must not be explicit: %+v", info)
	}
	if !strings.HasPrefix(info.Summary, "Workspace-wide") {
		t.Fatalf("summary must name workspace-wide scope: %q", info.Summary)
	}
}

func TestExplicitIDsTrimsBlanks(t *testing.T) {
	if got := ExplicitIDs([]string{"  ", ""}); got != nil {
		t.Fatalf("expected nil for blank ids, got %v", got)
	}
	if got := ExplicitIDs([]string{" a ", "", "b"}); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("unexpected ids: %v", got)
	}
}
