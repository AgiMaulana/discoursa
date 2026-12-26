package analytics

import (
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
)

func TestAnalyzeCreatorEngagement(t *testing.T) {
	comments := []models.Comment{
		{ID: "1", PostShortcode: "P1", Username: "viewer1", Text: "This breakdown on camera settings was super clear and practical!", LikeCount: 14, CreatedAt: "2026-12-26T13:15:00Z"},
		{ID: "2", PostShortcode: "P1", Username: "agitech", Text: "Glad it helped! Let me know what lens you want next.", IsReply: true, LikeCount: 5, CreatedAt: "2026-12-26T13:30:00Z"},
		{ID: "3", PostShortcode: "P1", Username: "viewer2", Text: "Can you share the color grading LUT settings too?", IsReply: true, LikeCount: 9, CreatedAt: "2026-12-26T13:45:00Z"},
		{ID: "4", PostShortcode: "P2", Username: "viewer3", Text: "🔥🔥", LikeCount: 0, CreatedAt: "2026-12-26T19:00:00Z"},
	}
	metrics := []CreatorMetricInput{
		{PostShortcode: "P1", MetricName: "views", Value: 10000},
		{PostShortcode: "P1", MetricName: "saves", Value: 450},
		{PostShortcode: "P1", MetricName: "shares", Value: 120},
		{PostShortcode: "P1", MetricName: "follows_gained", Value: 85},
		{PostShortcode: "P1", MetricName: "avg_watch_pct", Value: 68.5},
	}

	rep := AnalyzeCreatorEngagement(comments, nil, metrics, "@agitech")
	if rep.TotalPosts != 2 || rep.TotalComments != 4 {
		t.Fatalf("unexpected totals: %+v", rep)
	}
	if rep.ConversationDepthScore <= 0 {
		t.Fatalf("expected positive conversation depth score, got %v", rep.ConversationDepthScore)
	}
	if !rep.Insights.HasImportedInsights || rep.Insights.TotalSaves != 450 || rep.Insights.SaveRatePct != 4.5 {
		t.Fatalf("unexpected imported insights: %+v", rep.Insights)
	}
	if rep.ReplyImpact.PostsWithCreatorReply != 1 || rep.ReplyImpact.PostsWithoutCreatorReply != 1 {
		t.Fatalf("unexpected reply impact: %+v", rep.ReplyImpact)
	}
	if len(rep.PeakActivityHours) == 0 || rep.PeakActivityHours[0].HourUTC != 13 {
		t.Fatalf("expected peak hour 13 UTC, got %+v", rep.PeakActivityHours)
	}
}
