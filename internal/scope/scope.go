// Package scope builds explicit, serializable data-scope metadata shared by analysis, sync, and report APIs.
package scope

import (
	"fmt"
	"sort"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// Kinds of analysis scope.
const (
	KindWorkspace = "workspace"
	KindCampaign  = "campaign"
	KindSnapshots = "snapshots"
	KindNone      = "none"
)

// Info describes exactly which data an analysis, sync, or report consumed.
type Info struct {
	Kind          string   `json:"kind"`
	Explicit      bool     `json:"explicit"`
	SnapshotIDs   []string `json:"snapshot_ids"`
	SnapshotCount int      `json:"snapshot_count"`
	PostCount     int      `json:"post_count"`
	Posts         []string `json:"posts"`
	CommentCount  int      `json:"comment_count"`
	DateFrom      string   `json:"date_from"`
	DateTo        string   `json:"date_to"`
	CollectedFrom string   `json:"collected_from"`
	CollectedTo   string   `json:"collected_to"`
	Summary       string   `json:"summary"`
}

// None returns an explicit empty scope.
func None() Info {
	return Info{Kind: KindNone, Explicit: true, SnapshotIDs: []string{}, Posts: []string{}, Summary: "No snapshots selected"}
}

// Build computes scope metadata from the snapshots actually resolved and the comments actually analyzed.
func Build(kind string, explicit bool, snaps []store.Snapshot, comments []models.Comment) Info {
	info := Info{
		Kind:        kind,
		Explicit:    explicit,
		SnapshotIDs: make([]string, 0, len(snaps)),
		Posts:       []string{},
	}
	postSet := map[string]bool{}
	for _, s := range snaps {
		info.SnapshotIDs = append(info.SnapshotIDs, s.ID)
		if s.Shortcode != "" && !postSet[s.Shortcode] {
			postSet[s.Shortcode] = true
		}
		if s.CollectedAt != "" {
			if info.CollectedFrom == "" || s.CollectedAt < info.CollectedFrom {
				info.CollectedFrom = s.CollectedAt
			}
			if s.CollectedAt > info.CollectedTo {
				info.CollectedTo = s.CollectedAt
			}
		}
	}
	for _, c := range comments {
		if c.PostShortcode != "" && !postSet[c.PostShortcode] {
			postSet[c.PostShortcode] = true
		}
		if d := commentDate(c.CreatedAt); d != "" {
			if info.DateFrom == "" || d < info.DateFrom {
				info.DateFrom = d
			}
			if d > info.DateTo {
				info.DateTo = d
			}
		}
	}
	for p := range postSet {
		info.Posts = append(info.Posts, p)
	}
	sort.Strings(info.Posts)
	info.SnapshotCount = len(snaps)
	info.PostCount = len(info.Posts)
	info.CommentCount = len(comments)
	info.Summary = buildSummary(info)
	return info
}

func commentDate(raw string) string {
	if len(raw) < 10 {
		return ""
	}
	d := raw[:10]
	for i, r := range d {
		if i == 4 || i == 7 {
			if r != '-' {
				return ""
			}
			continue
		}
		if r < '0' || r > '9' {
			return ""
		}
	}
	return d
}

func buildSummary(i Info) string {
	var label string
	switch i.Kind {
	case KindWorkspace:
		label = "Workspace-wide"
	case KindCampaign:
		label = fmt.Sprintf("Campaign scope (%d snapshots)", i.SnapshotCount)
	case KindSnapshots:
		label = fmt.Sprintf("Selected scope (%d snapshot%s)", i.SnapshotCount, plural(i.SnapshotCount))
	default:
		return i.Summary
	}
	posts := strings.Join(i.Posts, ", ")
	if len(i.Posts) > 4 {
		posts = strings.Join(i.Posts[:4], ", ") + fmt.Sprintf(" +%d more", len(i.Posts)-4)
	}
	if posts == "" {
		posts = "—"
	}
	dates := "—"
	if i.DateFrom != "" || i.DateTo != "" {
		dates = i.DateFrom + " → " + i.DateTo
	}
	return fmt.Sprintf("%s · %d snapshot%s · %d post%s (%s) · %d comments · comment dates %s",
		label, i.SnapshotCount, plural(i.SnapshotCount), i.PostCount, plural(i.PostCount), posts, i.CommentCount, dates)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ExplicitIDs returns a copy of user-supplied snapshot IDs, trimming blanks, or nil if empty.
func ExplicitIDs(ids []string) []string {
	var out []string
	for _, id := range ids {
		if s := strings.TrimSpace(id); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// UniqueIDs trims blanks and returns snapshot IDs in first-seen order with duplicates removed.
func UniqueIDs(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ExplicitIDs(ids) {
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// ResolveSnapshotIDs returns the requested snapshot IDs; when none were requested it falls back
// to all snapshots in the workspace (campaign-filtered when campaignID is non-empty).
func ResolveSnapshotIDs(st *store.Store, wsID string, requested []string, campaignID string) (ids []string, explicit bool, kind string, err error) {
	ids = UniqueIDs(requested)
	if len(ids) > 0 {
		return ids, true, KindSnapshots, nil
	}
	snaps, err := st.ListSnapshots(wsID, campaignID)
	if err != nil {
		return nil, false, KindWorkspace, err
	}
	for _, s := range snaps {
		ids = append(ids, s.ID)
	}
	if strings.TrimSpace(campaignID) != "" {
		return ids, false, KindCampaign, nil
	}
	return ids, false, KindWorkspace, nil
}
