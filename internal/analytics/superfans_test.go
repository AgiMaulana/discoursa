package analytics

import (
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
)

func TestAnalyzeSuperfansAndRetention(t *testing.T) {
	comments := []models.Comment{
		{ID: "1", PostShortcode: "EP1", UserID: "u1", Username: "superfan", Text: "Amazing episode 1, loved the breakdown!", LikeCount: 10},
		{ID: "2", PostShortcode: "EP1", UserID: "u2", Username: "returningfan", Text: "Super helpful tips here!", LikeCount: 4},
		{ID: "3", PostShortcode: "EP1", UserID: "u3", Username: "newbie", Text: "First time watching!", LikeCount: 1},
		{ID: "4", PostShortcode: "EP2", UserID: "u1", Username: "superfan", Text: "Back for episode 2! Even better!", LikeCount: 12},
		{ID: "5", PostShortcode: "EP2", UserID: "u2", Username: "returningfan", Text: "Thanks for making part 2!", LikeCount: 6},
		{ID: "6", PostShortcode: "EP3", UserID: "u1", Username: "superfan", Text: "Episode 3 delivered again!", LikeCount: 15},
	}

	rep := AnalyzeSuperfansAndRetention(comments, []string{"EP1", "EP2", "EP3"})
	if rep.TotalUniqueCommenters != 3 {
		t.Fatalf("expected 3 unique commenters, got %d", rep.TotalUniqueCommenters)
	}
	if rep.CoreSuperfanCount != 1 || rep.ReturningCount != 1 || rep.NewCount != 1 {
		t.Fatalf("expected 1 core, 1 returning, 1 new; got core=%d ret=%d new=%d",
			rep.CoreSuperfanCount, rep.ReturningCount, rep.NewCount)
	}
	if len(rep.SeriesRetention) != 2 {
		t.Fatalf("expected 2 retention transitions (EP1->EP2, EP2->EP3), got %d", len(rep.SeriesRetention))
	}
	if rep.SeriesRetention[0].RetainedCount != 2 || rep.SeriesRetention[1].RetainedCount != 1 {
		t.Fatalf("unexpected retention counts: %+v", rep.SeriesRetention)
	}
}
