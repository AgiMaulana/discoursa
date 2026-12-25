package history

import (
	"github.com/AgiMaulana/discoursa/internal/models"
)

// DiffResult summarizes changes between a previous snapshot and a new scrape of the same post.
type DiffResult struct {
	PreviousEntryID          string         `json:"previous_entry_id"`
	PreviousScrapedAt        string         `json:"previous_scraped_at"`
	PreviousCount            int            `json:"previous_count"`
	NewCommentIDs            []string       `json:"new_comment_ids"`
	NewCount                 int            `json:"new_count"`
	NewlyCapturedCount       int            `json:"newly_captured_count"`
	NewlyPostedCount         int            `json:"newly_posted_count"`
	NewlyPostedIDs           []string       `json:"newly_posted_ids"`
	OldCommentsCapturedPlus1 []string       `json:"old_comments_captured_plus1,omitempty"`
	Label                    string         `json:"label"`
	LikeDeltas               map[string]int `json:"like_deltas,omitempty"`
	TotalLikeGain            int            `json:"total_like_gain"`
}

func commentIdentity(c models.Comment) string {
	if c.ID != "" {
		return c.ID
	}
	return c.Username + "|" + c.CreatedAt + "|" + c.Text
}

// ComputeDiff identifies newly arrived comments and positive like gains since prev.
func ComputeDiff(prev *Snapshot, current []models.Comment) *DiffResult {
	if prev == nil {
		return nil
	}
	prevLikes := make(map[string]int, len(prev.Comments))
	for _, c := range prev.Comments {
		prevLikes[commentIdentity(c)] = c.LikeCount
	}

	newIDs := make([]string, 0)
	likeDeltas := make(map[string]int)
	totalGain := 0

	for _, c := range current {
		key := commentIdentity(c)
		oldLikes, existed := prevLikes[key]
		if !existed {
			newIDs = append(newIDs, key)
			continue
		}
		if diff := c.LikeCount - oldLikes; diff > 0 {
			likeDeltas[key] = diff
			totalGain += diff
		}
	}

	res := &DiffResult{
		PreviousEntryID:   prev.Entry.ID,
		PreviousScrapedAt: prev.Entry.ScrapedAt,
		PreviousCount:     len(prev.Comments),
		NewCommentIDs:     newIDs,
		NewCount:          len(newIDs),
		LikeDeltas:        likeDeltas,
		TotalLikeGain:     totalGain,
	}
	classifyDiffFreshness(res, prev.Entry.ScrapedAt, current)
	return res
}
