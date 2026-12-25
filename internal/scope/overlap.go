package scope

import (
	"fmt"
	"sort"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// Overlap warning kinds.
const (
	OverlapIdentical = "identical"
	OverlapSubset    = "subset"
	OverlapPartial   = "partial"
	OverlapSamePost  = "same_post_disjoint"
)

// OverlapWarning describes overlap between two snapshots that could double-count comments,
// inflate audience overlap, or invalidate a returning-audience baseline.
type OverlapWarning struct {
	PostShortcode   string  `json:"post_shortcode"`
	SnapshotAID     string  `json:"snapshot_a_id"`
	SnapshotALabel  string  `json:"snapshot_a_label"`
	SnapshotACount  int     `json:"snapshot_a_count"`
	SnapshotBID     string  `json:"snapshot_b_id"`
	SnapshotBLabel  string  `json:"snapshot_b_label"`
	SnapshotBCount  int     `json:"snapshot_b_count"`
	SharedCount     int     `json:"shared_count"`
	UnionCount      int     `json:"union_count"`
	JaccardPct      float64 `json:"jaccard_pct"`
	Kind            string  `json:"kind"`
	LikelyDuplicate bool    `json:"likely_duplicate"`
	Message         string  `json:"message"`
}

func commentKey(c models.Comment) string {
	if c.ID != "" {
		return "id|" + c.ID
	}
	return "txt|" + c.Username + "|" + c.CreatedAt + "|" + c.Text
}

// DetectOverlaps compares snapshots pairwise for shared comments, duplicate captures, or shared posts.
// commentsBySnapshot must map snapshot ID -> raw comments in that snapshot.
func DetectOverlaps(snaps []store.Snapshot, commentsBySnapshot map[string][]models.Comment) []OverlapWarning {
	var out []OverlapWarning
	sets := make(map[string]map[string]bool, len(snaps))
	for _, s := range snaps {
		set := map[string]bool{}
		for _, c := range commentsBySnapshot[s.ID] {
			set[commentKey(c)] = true
		}
		sets[s.ID] = set
	}
	for i := range len(snaps) {
		for j := i + 1; j < len(snaps); j++ {
			a, b := snaps[i], snaps[j]
			sa, sb := sets[a.ID], sets[b.ID]
			shared := 0
			for k := range sa {
				if sb[k] {
					shared++
				}
			}
			union := len(sa) + len(sb) - shared
			samePost := a.Shortcode != "" && b.Shortcode != "" && a.Shortcode == b.Shortcode
			if shared == 0 && !samePost {
				continue
			}
			w := OverlapWarning{
				PostShortcode:  firstNonEmpty(a.Shortcode, b.Shortcode),
				SnapshotAID:    a.ID,
				SnapshotALabel: firstNonEmpty(a.Label, a.Shortcode, a.ID),
				SnapshotACount: len(sa),
				SnapshotBID:    b.ID,
				SnapshotBLabel: firstNonEmpty(b.Label, b.Shortcode, b.ID),
				SnapshotBCount: len(sb),
				SharedCount:    shared,
				UnionCount:     union,
			}
			if union > 0 {
				w.JaccardPct = round1(float64(shared) / float64(union) * 100)
			}
			switch {
			case shared > 0 && shared == len(sa) && shared == len(sb):
				w.Kind = OverlapIdentical
				w.LikelyDuplicate = true
			case shared > 0 && shared == len(sa) || shared > 0 && shared == len(sb):
				w.Kind = OverlapSubset
				w.LikelyDuplicate = shared > 0 && float64(shared)/float64(maxInt(len(sa), len(sb))) >= 0.5
			case shared > 0:
				w.Kind = OverlapPartial
				w.LikelyDuplicate = union > 0 && float64(shared)/float64(union) >= 0.8
			default:
				w.Kind = OverlapSamePost
			}
			w.Message = overlapMessage(w)
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LikelyDuplicate != out[j].LikelyDuplicate {
			return out[i].LikelyDuplicate
		}
		return out[i].SharedCount > out[j].SharedCount
	})
	return out
}

func overlapMessage(w OverlapWarning) string {
	switch w.Kind {
	case OverlapIdentical:
		return fmt.Sprintf("Likely duplicate snapshots for post %s: \"%s\" and \"%s\" contain the same %d comments.",
			w.PostShortcode, w.SnapshotALabel, w.SnapshotBLabel, w.SharedCount)
	case OverlapSubset:
		return fmt.Sprintf("Snapshot \"%s\" (%d comments) overlaps %d comments with \"%s\" (%d comments) on post %s — counts may double-count.",
			w.SnapshotALabel, w.SnapshotACount, w.SharedCount, w.SnapshotBLabel, w.SnapshotBCount, w.PostShortcode)
	case OverlapPartial:
		return fmt.Sprintf("Partial overlap on post %s: \"%s\" and \"%s\" share %d of %d comments (%.1f%% Jaccard).",
			w.PostShortcode, w.SnapshotALabel, w.SnapshotBLabel, w.SharedCount, w.UnionCount, w.JaccardPct)
	default:
		return fmt.Sprintf("Snapshots \"%s\" and \"%s\" capture the same post %s but share no comment IDs — treat as repeated captures, not independent audiences.",
			w.SnapshotALabel, w.SnapshotBLabel, w.PostShortcode)
	}
}

// BaselineWarning returns a non-empty explanation when the chosen baseline snapshots are not a
// suitable distinct comparison for the current selection (same post or overlapping comments).
func BaselineWarning(currentSnaps, baselineSnaps []store.Snapshot, currentComments []models.Comment, currentBySnap, baselineBySnap map[string][]models.Comment) string {
	if len(baselineSnaps) == 0 {
		return ""
	}
	curPosts := map[string]bool{}
	for _, s := range currentSnaps {
		if s.Shortcode != "" {
			curPosts[strings.ToLower(s.Shortcode)] = true
		}
	}
	for _, c := range currentComments {
		if c.PostShortcode != "" {
			curPosts[strings.ToLower(c.PostShortcode)] = true
		}
	}
	curSet := map[string]bool{}
	for _, cs := range currentBySnap {
		for _, c := range cs {
			curSet[commentKey(c)] = true
		}
	}
	for _, c := range currentComments {
		curSet[commentKey(c)] = true
	}
	for _, b := range baselineSnaps {
		if b.Shortcode != "" && curPosts[strings.ToLower(b.Shortcode)] {
			return fmt.Sprintf("Baseline \"%s\" captures the same post %s as the current selection — choose a distinct prior post/period for returning-audience comparison.",
				firstNonEmpty(b.Label, b.Shortcode, b.ID), b.Shortcode)
		}
		for _, c := range baselineBySnap[b.ID] {
			if curSet[commentKey(c)] {
				return fmt.Sprintf("Baseline \"%s\" shares comments with the current selection — returning-audience comparison is unavailable until a distinct baseline is chosen.",
					firstNonEmpty(b.Label, b.Shortcode, b.ID))
			}
		}
	}
	return ""
}

// DeduplicateSelection returns snapshot IDs with likely duplicates removed, keeping the
// newest (then largest) snapshot per post/duplicate cluster.
func DeduplicateSelection(snaps []store.Snapshot, commentsBySnapshot map[string][]models.Comment) (kept []string, excluded []string) {
	overlaps := DetectOverlaps(snaps, commentsBySnapshot)
	drop := map[string]bool{}
	for _, w := range overlaps {
		if !w.LikelyDuplicate || w.Kind == OverlapSamePost {
			continue
		}
		var a, b store.Snapshot
		for _, s := range snaps {
			if s.ID == w.SnapshotAID {
				a = s
			}
			if s.ID == w.SnapshotBID {
				b = s
			}
		}
		winner, loser := pickSnapshot(a, b, len(commentsBySnapshot[a.ID]), len(commentsBySnapshot[b.ID]))
		_ = winner
		if !drop[loser.ID] {
			drop[loser.ID] = true
		}
	}
	seen := map[string]bool{}
	for _, s := range snaps {
		if seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		if drop[s.ID] {
			excluded = append(excluded, s.ID)
		} else {
			kept = append(kept, s.ID)
		}
	}
	return kept, excluded
}

func pickSnapshot(a, b store.Snapshot, countA, countB int) (winner, loser store.Snapshot) {
	if a.CollectedAt > b.CollectedAt {
		return a, b
	}
	if b.CollectedAt > a.CollectedAt {
		return b, a
	}
	if countA >= countB {
		return a, b
	}
	return b, a
}

func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
