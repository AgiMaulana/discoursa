package history

import (
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
)

// classifyDiffFreshness splits "new since last run" comment IDs into genuinely newly posted
// comments (created after the previous snapshot) vs. newly captured older comments (already
// existed at the previous scrape time but were missing from that snapshot, e.g. pagination
// variance, changed limit, or a partial earlier capture). Without this split, "New Since Last
// Run" wrongly implies every new ID was posted since the previous scrape.
func classifyDiffFreshness(res *DiffResult, prevScrapedAt string, current []models.Comment) {
	if res == nil {
		return
	}
	prevTime, hasPrevTime := parseSnapshotTime(prevScrapedAt)
	newSet := make(map[string]bool, len(res.NewCommentIDs))
	for _, id := range res.NewCommentIDs {
		newSet[id] = true
	}

	posted := make([]string, 0)
	captured := make([]string, 0)
	for _, c := range current {
		key := commentIdentity(c)
		if !newSet[key] {
			continue
		}
		if hasPrevTime {
			if ct, ok := parseCommentCreatedAt(c); ok {
				if ct.After(prevTime) {
					posted = append(posted, key)
					continue
				}
				captured = append(captured, key)
				continue
			}
		}
		// Unknown creation time or previous scrape time: cannot claim newly posted.
		captured = append(captured, key)
	}
	res.NewlyPostedIDs = posted
	res.NewlyPostedCount = len(posted)
	res.NewlyCapturedCount = len(captured)
	res.OldCommentsCapturedPlus1 = captured

	switch {
	case len(res.NewCommentIDs) == 0:
		res.Label = "No new comments captured since last run"
	case len(captured) == 0:
		res.Label = "New since last run: newly posted (comment timestamp after previous collection)"
	case len(posted) == 0:
		res.Label = "Newly captured since last run (posted before the previous collection - not necessarily new activity)"
	default:
		res.Label = "New since last run: mix of newly posted and newly captured older comments"
	}
}

func parseSnapshotTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}

func parseCommentCreatedAt(c models.Comment) (time.Time, bool) {
	if c.CreatedAtTimestamp > 0 {
		return time.Unix(c.CreatedAtTimestamp, 0).UTC(), true
	}
	raw := strings.TrimSpace(c.CreatedAt)
	if raw == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), true
	}
	// Some export/import paths carry "YYYY-MM-DD HH:MM:SS" without a zone; treat as UTC.
	if t, err := time.Parse("2006-01-02 15:04:05", raw); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}
