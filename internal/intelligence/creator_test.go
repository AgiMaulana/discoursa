package intelligence

import (
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestAnalyzeCreatorIntelligence(t *testing.T) {
	posts := []store.Post{
		{Shortcode: "REEL1", Format: "reel"},
		{Shortcode: "CAR1", Format: "carousel"},
	}
	comments := []models.Comment{
		{ID: "1", PostShortcode: "REEL1", Username: "u1", Text: "Part 2 please! Make a video showing the exact camera lens and lighting setup.", LikeCount: 25},
		{ID: "2", PostShortcode: "REEL1", Username: "u2", Text: "A bit too fast in the middle, I got confused on the color grading step.", LikeCount: 10},
		{ID: "3", PostShortcode: "REEL1", Username: "u3", Text: "Love this tutorial! Super helpful and clear breakdown.", LikeCount: 18},
		{ID: "4", PostShortcode: "CAR1", Username: "u4", Text: "I disagree, this take is wrong and overrated actually.", LikeCount: 4},
		{ID: "5", PostShortcode: "CAR1", Username: "u5", Text: "Unpopular opinion but nope, I totally disagree with slide 3.", LikeCount: 6},
	}

	rep := AnalyzeCreatorIntelligence(comments, posts)
	if rep.SubstantiveComments != 5 {
		t.Fatalf("expected 5 substantive comments, got %d", rep.SubstantiveComments)
	}
	if len(rep.ViewerRequests) < 2 {
		t.Fatalf("expected viewer request clusters (part2, gear, topic), got %+v", rep.ViewerRequests)
	}
	if len(rep.ConfusionSignals) < 2 {
		t.Fatalf("expected confusion signals (pacing, lost), got %+v", rep.ConfusionSignals)
	}
	if len(rep.FormatBenchmarks) != 2 {
		t.Fatalf("expected 2 format benchmarks (reel, carousel), got %+v", rep.FormatBenchmarks)
	}
	foundPolarizing := false
	for _, d := range rep.DebateRadar {
		if d.Shortcode == "CAR1" && d.Classification == "Debate / Polarizing" {
			foundPolarizing = true
		}
	}
	if !foundPolarizing {
		t.Fatalf("expected CAR1 to be classified Debate / Polarizing, got %+v", rep.DebateRadar)
	}
}
