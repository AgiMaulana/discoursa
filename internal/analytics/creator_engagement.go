package analytics

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
)

// CreatorPostInput provides lightweight post metadata for engagement calculations.
type CreatorPostInput struct {
	Shortcode       string
	Label           string
	Format          string
	PublicLikeCount *int
	PublicViewCount *int
	PublicPlayCount *int
}

// CreatorMetricInput provides lightweight imported Insights metrics (views, saves, shares, etc.).
type CreatorMetricInput struct {
	PostShortcode string
	MetricName    string
	Value         float64
}

// HourlyActivityBucket represents audience comment activity for a given hour of day (UTC).
type HourlyActivityBucket struct {
	HourUTC  int     `json:"hour_utc"`
	Label    string  `json:"label"`
	Count    int     `json:"count"`
	SharePct float64 `json:"share_pct"`
}

// CreatorReplyImpact summarizes how creator replies correlate with comment volume.
type CreatorReplyImpact struct {
	CreatorHandle            string  `json:"creator_handle,omitempty"`
	CreatorRepliesCount      int     `json:"creator_replies_count"`
	PostsWithCreatorReply    int     `json:"posts_with_creator_reply"`
	PostsWithoutCreatorReply int     `json:"posts_without_creator_reply"`
	AvgCommentsWithReply     float64 `json:"avg_comments_with_reply"`
	AvgCommentsWithoutReply  float64 `json:"avg_comments_without_reply"`
	Insight                  string  `json:"insight"`
}

// CreatorInsightsTotals aggregates imported/public reach, views, saves, shares, and follows.
type CreatorInsightsTotals struct {
	HasImportedInsights bool    `json:"has_imported_insights"`
	TotalViews          float64 `json:"total_views"`
	TotalReach          float64 `json:"total_reach"`
	TotalSaves          float64 `json:"total_saves"`
	TotalShares         float64 `json:"total_shares"`
	TotalFollowsGained  float64 `json:"total_follows_gained"`
	AvgWatchPct         float64 `json:"avg_watch_pct"`
	CommentsPer1KViews  float64 `json:"comments_per_1k_views"`
	SaveRatePct         float64 `json:"save_rate_pct"`
	ShareRatePct        float64 `json:"share_rate_pct"`
}

// CreatorPostMetricRow holds per-post creator engagement quality and efficiency metrics.
type CreatorPostMetricRow struct {
	Shortcode              string  `json:"shortcode"`
	Label                  string  `json:"label"`
	Format                 string  `json:"format"`
	TotalComments          int     `json:"total_comments"`
	SubstantiveComments    int     `json:"substantive_comments"`
	SubstantiveRatePct     float64 `json:"substantive_rate_pct"`
	ReplyCount             int     `json:"reply_count"`
	ReplyRatioPct          float64 `json:"reply_ratio_pct"`
	AvgCommentLength       float64 `json:"avg_comment_length"`
	AvgCommentLikes        float64 `json:"avg_comment_likes"`
	ConversationDepthScore float64 `json:"conversation_depth_score"`
	Views                  float64 `json:"views,omitempty"`
	Saves                  float64 `json:"saves,omitempty"`
	Shares                 float64 `json:"shares,omitempty"`
	CommentsPer1KViews     float64 `json:"comments_per_1k_views,omitempty"`
	SaveRatePct            float64 `json:"save_rate_pct,omitempty"`
	CreatorReplied         bool    `json:"creator_replied"`
}

// CreatorEngagementReport bundles conversation depth, imported insights efficiency, reply impact, and peak hours.
type CreatorEngagementReport struct {
	TotalPosts             int                    `json:"total_posts"`
	TotalComments          int                    `json:"total_comments"`
	SubstantiveComments    int                    `json:"substantive_comments"`
	SubstantiveRatePct     float64                `json:"substantive_rate_pct"`
	ReplyCount             int                    `json:"reply_count"`
	ReplyRatioPct          float64                `json:"reply_ratio_pct"`
	AvgCommentLength       float64                `json:"avg_comment_length"`
	ConversationDepthScore float64                `json:"conversation_depth_score"`
	Insights               CreatorInsightsTotals  `json:"insights"`
	ReplyImpact            CreatorReplyImpact     `json:"reply_impact"`
	PeakActivityHours      []HourlyActivityBucket `json:"peak_activity_hours,omitempty"`
	PostMetrics            []CreatorPostMetricRow `json:"post_metrics,omitempty"`
}

// AnalyzeCreatorEngagement computes creator-focused engagement quality, reply impact, posting windows,
// and efficiency ratios by combining comments, public post counters, and optional imported Insights metrics.
func AnalyzeCreatorEngagement(
	comments []models.Comment,
	posts []CreatorPostInput,
	metrics []CreatorMetricInput,
	creatorHandle string,
) CreatorEngagementReport {
	rep := CreatorEngagementReport{
		TotalComments: len(comments),
	}
	normCreator := NormalizeHandle(creatorHandle)
	rep.ReplyImpact.CreatorHandle = normCreator

	postMeta := map[string]CreatorPostInput{}
	for _, p := range posts {
		sc := strings.TrimSpace(p.Shortcode)
		if sc != "" {
			postMeta[sc] = p
		}
	}

	type postAgg struct {
		row           CreatorPostMetricRow
		totalLen      int
		totalLikes    int
		creatorPosted bool
	}
	byPost := map[string]*postAgg{}
	getPost := func(sc string) *postAgg {
		sc = strings.TrimSpace(sc)
		if sc == "" {
			sc = "general"
		}
		if a, ok := byPost[sc]; ok {
			return a
		}
		meta := postMeta[sc]
		label := strings.TrimSpace(meta.Label)
		if label == "" {
			label = sc
		}
		format := strings.TrimSpace(meta.Format)
		if format == "" {
			format = "post"
		}
		a := &postAgg{
			row: CreatorPostMetricRow{
				Shortcode: sc,
				Label:     label,
				Format:    format,
			},
		}
		if meta.PublicViewCount != nil && *meta.PublicViewCount > 0 {
			a.row.Views = float64(*meta.PublicViewCount)
		} else if meta.PublicPlayCount != nil && *meta.PublicPlayCount > 0 {
			a.row.Views = float64(*meta.PublicPlayCount)
		}
		byPost[sc] = a
		return a
	}

	hourCounts := make([]int, 24)
	validTimeCount := 0
	totalLen := 0

	for _, c := range comments {
		pa := getPost(c.PostShortcode)
		pa.row.TotalComments++
		pa.totalLikes += c.LikeCount
		runeLen := len([]rune(strings.TrimSpace(c.Text)))
		pa.totalLen += runeLen
		totalLen += runeLen

		if c.IsReply {
			rep.ReplyCount++
			pa.row.ReplyCount++
		}
		if isNoise, _ := ClassifyNoise(c.Text); !isNoise {
			rep.SubstantiveComments++
			pa.row.SubstantiveComments++
		}
		if normCreator != "" && NormalizeHandle(c.Username) == normCreator {
			pa.creatorPosted = true
			rep.ReplyImpact.CreatorRepliesCount++
		}
		if c.CreatedAtTimestamp > 0 {
			hourCounts[time.Unix(c.CreatedAtTimestamp, 0).UTC().Hour()]++
			validTimeCount++
		} else if ts, ok := parseCommentTimestamp(c.CreatedAt); ok {
			hourCounts[ts.UTC().Hour()]++
			validTimeCount++
		}
	}

	// Join imported Insights metrics (views, reach, saves, shares, follows, watch pct)
	var watchPctSum float64
	var watchPctCnt int
	for _, m := range metrics {
		name := strings.ToLower(strings.TrimSpace(m.MetricName))
		sc := strings.TrimSpace(m.PostShortcode)
		switch name {
		case "views":
			rep.Insights.HasImportedInsights = true
			rep.Insights.TotalViews += m.Value
			if sc != "" {
				getPost(sc).row.Views += m.Value
			}
		case "reach":
			rep.Insights.HasImportedInsights = true
			rep.Insights.TotalReach += m.Value
		case "saves":
			rep.Insights.HasImportedInsights = true
			rep.Insights.TotalSaves += m.Value
			if sc != "" {
				getPost(sc).row.Saves += m.Value
			}
		case "shares":
			rep.Insights.HasImportedInsights = true
			rep.Insights.TotalShares += m.Value
			if sc != "" {
				getPost(sc).row.Shares += m.Value
			}
		case "follows_gained":
			rep.Insights.HasImportedInsights = true
			rep.Insights.TotalFollowsGained += m.Value
		case "avg_watch_pct":
			rep.Insights.HasImportedInsights = true
			watchPctSum += m.Value
			watchPctCnt++
		}
	}
	if watchPctCnt > 0 {
		rep.Insights.AvgWatchPct = round1(watchPctSum / float64(watchPctCnt))
	}

	// Fallback to public views if no imported views
	if rep.Insights.TotalViews == 0 {
		for _, pa := range byPost {
			rep.Insights.TotalViews += pa.row.Views
		}
	}

	if rep.TotalComments > 0 {
		rep.SubstantiveRatePct = pct(rep.SubstantiveComments, rep.TotalComments)
		rep.ReplyRatioPct = pct(rep.ReplyCount, rep.TotalComments)
		rep.AvgCommentLength = round1(float64(totalLen) / float64(rep.TotalComments))
		rep.ConversationDepthScore = computeConversationDepth(rep.SubstantiveRatePct, rep.ReplyRatioPct, rep.AvgCommentLength)
	}

	denom := rep.Insights.TotalViews
	if denom == 0 {
		denom = rep.Insights.TotalReach
	}
	if denom > 0 {
		rep.Insights.CommentsPer1KViews = round2(float64(rep.TotalComments) * 1000 / denom)
		rep.Insights.SaveRatePct = round2(rep.Insights.TotalSaves * 100 / denom)
		rep.Insights.ShareRatePct = round2(rep.Insights.TotalShares * 100 / denom)
	}

	// Build per-post rows + reply impact stats
	var withReplySum, withoutReplySum int
	for _, pa := range byPost {
		r := &pa.row
		r.CreatorReplied = pa.creatorPosted
		if r.TotalComments > 0 {
			r.SubstantiveRatePct = pct(r.SubstantiveComments, r.TotalComments)
			r.ReplyRatioPct = pct(r.ReplyCount, r.TotalComments)
			r.AvgCommentLength = round1(float64(pa.totalLen) / float64(r.TotalComments))
			r.AvgCommentLikes = round1(float64(pa.totalLikes) / float64(r.TotalComments))
			r.ConversationDepthScore = computeConversationDepth(r.SubstantiveRatePct, r.ReplyRatioPct, r.AvgCommentLength)
		}
		if r.Views > 0 {
			r.CommentsPer1KViews = round2(float64(r.TotalComments) * 1000 / r.Views)
			r.SaveRatePct = round2(r.Saves * 100 / r.Views)
		}
		if pa.creatorPosted {
			rep.ReplyImpact.PostsWithCreatorReply++
			withReplySum += r.TotalComments
		} else {
			rep.ReplyImpact.PostsWithoutCreatorReply++
			withoutReplySum += r.TotalComments
		}
		rep.PostMetrics = append(rep.PostMetrics, *r)
	}
	rep.TotalPosts = len(rep.PostMetrics)
	sort.Slice(rep.PostMetrics, func(i, j int) bool {
		if rep.PostMetrics[i].ConversationDepthScore != rep.PostMetrics[j].ConversationDepthScore {
			return rep.PostMetrics[i].ConversationDepthScore > rep.PostMetrics[j].ConversationDepthScore
		}
		return rep.PostMetrics[i].TotalComments > rep.PostMetrics[j].TotalComments
	})

	if rep.ReplyImpact.PostsWithCreatorReply > 0 {
		rep.ReplyImpact.AvgCommentsWithReply = round1(float64(withReplySum) / float64(rep.ReplyImpact.PostsWithCreatorReply))
	}
	if rep.ReplyImpact.PostsWithoutCreatorReply > 0 {
		rep.ReplyImpact.AvgCommentsWithoutReply = round1(float64(withoutReplySum) / float64(rep.ReplyImpact.PostsWithoutCreatorReply))
	}
	switch {
	case normCreator == "":
		rep.ReplyImpact.Insight = "Set your Creator @handle in Workspace Settings to measure how your replies lift comment velocity."
	case rep.ReplyImpact.PostsWithCreatorReply == 0:
		rep.ReplyImpact.Insight = fmt.Sprintf("No replies detected from @%s yet. Replying to early questions often sparks longer comment threads.", normCreator)
	case rep.ReplyImpact.PostsWithoutCreatorReply == 0:
		rep.ReplyImpact.Insight = fmt.Sprintf("@%s replied on all %d analyzed post(s) (avg %.1f comments/post).", normCreator, rep.ReplyImpact.PostsWithCreatorReply, rep.ReplyImpact.AvgCommentsWithReply)
	case rep.ReplyImpact.AvgCommentsWithReply > rep.ReplyImpact.AvgCommentsWithoutReply:
		rep.ReplyImpact.Insight = fmt.Sprintf("Posts where @%s replied averaged %.1f comments vs. %.1f without replies.", normCreator, rep.ReplyImpact.AvgCommentsWithReply, rep.ReplyImpact.AvgCommentsWithoutReply)
	default:
		rep.ReplyImpact.Insight = fmt.Sprintf("@%s replied on %d/%d posts (%.1f avg comments with reply vs. %.1f without).", normCreator, rep.ReplyImpact.PostsWithCreatorReply, rep.TotalPosts, rep.ReplyImpact.AvgCommentsWithReply, rep.ReplyImpact.AvgCommentsWithoutReply)
	}

	// Peak activity hours (top 5)
	if validTimeCount > 0 {
		buckets := make([]HourlyActivityBucket, 0, 24)
		for h, cnt := range hourCounts {
			if cnt == 0 {
				continue
			}
			buckets = append(buckets, HourlyActivityBucket{
				HourUTC:  h,
				Label:    fmt.Sprintf("%02d:00–%02d:59 UTC", h, h),
				Count:    cnt,
				SharePct: pct(cnt, validTimeCount),
			})
		}
		sort.Slice(buckets, func(i, j int) bool {
			if buckets[i].Count != buckets[j].Count {
				return buckets[i].Count > buckets[j].Count
			}
			return buckets[i].HourUTC < buckets[j].HourUTC
		})
		if len(buckets) > 5 {
			buckets = buckets[:5]
		}
		rep.PeakActivityHours = buckets
	}

	return rep
}

func computeConversationDepth(substantiveRatePct, replyRatioPct, avgLen float64) float64 {
	// Weighted 0–100 score: 50% substantive ratio, 25% reply depth (capped at 40% reply ratio = full), 25% avg length (capped at 80 chars = full)
	subPart := math.Min(100, substantiveRatePct) * 0.50
	replyPart := math.Min(100, replyRatioPct*2.5) * 0.25
	lenPart := math.Min(100, (avgLen/80.0)*100.0) * 0.25
	return round1(subPart + replyPart + lenPart)
}

func parseCommentTimestamp(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
