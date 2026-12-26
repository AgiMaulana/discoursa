package main

import (
	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/intelligence"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- Creator Mode Bindings ---

// RunCreatorIntelligence runs creator-focused intelligence lenses (Viewer Requests, Confusion, Debate Radar, Format Benchmarks).
func (a *App) RunCreatorIntelligence(snapshotIDs []string) (intelligence.CreatorIntelligenceReport, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return intelligence.CreatorIntelligenceReport{}, err
	}
	wsID := a.currentWorkspaceID()
	ids, err := a.resolveAllSnapshotIDs(st, wsID, snapshotIDs)
	if err != nil {
		return intelligence.CreatorIntelligenceReport{}, err
	}
	comments, _, err := st.LoadDeduplicatedComments(wsID, ids)
	if err != nil {
		return intelligence.CreatorIntelligenceReport{}, err
	}
	posts, _ := st.ListPosts(wsID)
	return intelligence.AnalyzeCreatorIntelligence(comments, posts), nil
}

// GetCreatorEngagementReport computes conversation depth, imported Insights efficiency,
// creator reply impact, and peak audience activity windows for the active workspace.
func (a *App) GetCreatorEngagementReport(snapshotIDs []string, creatorHandle string) (analytics.CreatorEngagementReport, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return analytics.CreatorEngagementReport{}, err
	}
	wsID := a.currentWorkspaceID()
	if len(snapshotIDs) == 0 {
		snaps, err := st.ListSnapshots(wsID, "")
		if err != nil {
			return analytics.CreatorEngagementReport{}, err
		}
		for _, s := range snaps {
			snapshotIDs = append(snapshotIDs, s.ID)
		}
	}
	comments, _, err := st.LoadDeduplicatedComments(wsID, snapshotIDs)
	if err != nil {
		return analytics.CreatorEngagementReport{}, err
	}
	posts, _ := st.ListPosts(wsID)
	postInputs := make([]analytics.CreatorPostInput, 0, len(posts))
	for _, p := range posts {
		postInputs = append(postInputs, analytics.CreatorPostInput{
			Shortcode:       p.Shortcode,
			Label:           p.Shortcode,
			Format:          p.Format,
			PublicLikeCount: p.PublicLikeCount,
			PublicViewCount: p.PublicViewCount,
			PublicPlayCount: p.PublicPlayCount,
		})
	}
	bms, _ := st.ListBusinessMetrics(wsID, "")
	metricInputs := make([]analytics.CreatorMetricInput, 0, len(bms))
	for _, m := range bms {
		metricInputs = append(metricInputs, analytics.CreatorMetricInput{
			PostShortcode: m.PostShortcode,
			MetricName:    m.MetricName,
			Value:         m.Value,
		})
	}
	handle := a.resolveWorkspaceBrandHandle(st, wsID, creatorHandle)
	return analytics.AnalyzeCreatorEngagement(comments, postInputs, metricInputs, handle), nil
}

// GetSuperfanReport classifies commenters into New / Returning / Core Superfans and computes series retention.
func (a *App) GetSuperfanReport(snapshotIDs []string) (analytics.SuperfanReport, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return analytics.SuperfanReport{}, err
	}
	wsID := a.currentWorkspaceID()
	ids, err := a.resolveAllSnapshotIDs(st, wsID, snapshotIDs)
	if err != nil {
		return analytics.SuperfanReport{}, err
	}
	comments, _, err := st.LoadDeduplicatedComments(wsID, ids)
	if err != nil {
		return analytics.SuperfanReport{}, err
	}
	posts, _ := st.ListPosts(wsID)
	order := make([]string, 0, len(posts))
	for _, p := range posts {
		if p.Shortcode != "" {
			order = append(order, p.Shortcode)
		}
	}
	return analytics.AnalyzeSuperfansAndRetention(comments, order), nil
}

// buildCreatorEngagementFromStore is shared helper for dashboard/reports if needed.
func buildCreatorPostInputs(posts []store.Post) []analytics.CreatorPostInput {
	out := make([]analytics.CreatorPostInput, 0, len(posts))
	for _, p := range posts {
		out = append(out, analytics.CreatorPostInput{
			Shortcode:       p.Shortcode,
			Label:           p.Shortcode,
			Format:          p.Format,
			PublicLikeCount: p.PublicLikeCount,
			PublicViewCount: p.PublicViewCount,
			PublicPlayCount: p.PublicPlayCount,
		})
	}
	return out
}
