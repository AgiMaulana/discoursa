package dashboard

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/content"
	"github.com/AgiMaulana/discoursa/internal/inbox"
	"github.com/AgiMaulana/discoursa/internal/indo"
	"github.com/AgiMaulana/discoursa/internal/intelligence"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

var creatorRequestRe = regexp.MustCompile(`(?i)\b(part\s*2|part\s*two|lanjut|lanjutan|bikinin|bikin\s+video|buat\s+video|tutorial|review\s+dong|bahas\s+dong|please\s+make|can\s+you\s+make|next\s+video|follow\s*up|spill\s+dong|link\s+gear|camera\s+what|what\s+camera)\b`)

// CreatorPostHighlight summarizes a high-performing post for Creator Mode.
type CreatorPostHighlight struct {
	Shortcode          string  `json:"shortcode"`
	Label              string  `json:"label"`
	Platform           string  `json:"platform"`
	TotalComments      int     `json:"total_comments"`
	SubstantiveCount   int     `json:"substantive_count"`
	SubstantiveRatePct float64 `json:"substantive_rate_pct"`
	QuestionCount      int     `json:"question_count"`
	AvgLikes           float64 `json:"avg_likes"`
}

// CreatorDashboardSummary provides a content-creator-focused overview payload.
type CreatorDashboardSummary struct {
	Greeting            string                            `json:"greeting"`
	Headline            string                            `json:"headline"`
	TotalPostsAnalyzed  int                               `json:"total_posts_analyzed"`
	SubstantiveRatePct  float64                           `json:"substantive_rate_pct"`
	UnansweredQuestions int                               `json:"unanswered_questions"`
	ViewerRequestCount  int                               `json:"viewer_request_count"`
	PraiseCount         int                               `json:"praise_count"`
	ReturningSuperfans  int                               `json:"returning_superfans"`
	FatigueAlertCount   int                               `json:"fatigue_alert_count"`
	Engagement          analytics.CreatorEngagementReport `json:"engagement"`
	TopPosts            []CreatorPostHighlight            `json:"top_posts,omitempty"`
	TopRequests         []string                          `json:"top_requests,omitempty"`
}

// PlatformCoverage summarizes cross-platform imported and collected datasets.
type PlatformCoverage struct {
	Platform      string `json:"platform"`
	SnapshotCount int    `json:"snapshot_count"`
	CommentCount  int    `json:"comment_count"`
}

// PipelineSummary summarizes Editorial Calendar, UGC, KOL Shortlist, and Experiment counts.
type PipelineSummary struct {
	CalendarTotal        int                           `json:"calendar_total"`
	CalendarByStage      map[string]int                `json:"calendar_by_stage"`
	UpcomingDeadlines    []store.EditorialCalendarItem `json:"upcoming_deadlines,omitempty"`
	UGCTotal             int                           `json:"ugc_total"`
	UGCGranted           int                           `json:"ugc_granted"`
	UGCPublished         int                           `json:"ugc_published"`
	ActiveExperiments    int                           `json:"active_experiments"`
	CompletedExperiments int                           `json:"completed_experiments"`
	ShortlistedKOLs      int                           `json:"shortlisted_kols"`
	ActiveWatchRules     int                           `json:"active_watch_rules"`
	UnreadAlerts         int                           `json:"unread_alerts"`
}

// CommandDashboard is the unified v4.0 intelligence overview payload (supports Brand and Creator modes).
type CommandDashboard struct {
	WorkspaceName     string                           `json:"workspace_name"`
	ProfileMode       string                           `json:"profile_mode"`
	GeneratedAt       string                           `json:"generated_at"`
	TotalSnapshots    int                              `json:"total_snapshots"`
	TotalComments     int                              `json:"total_comments"`
	Platforms         []PlatformCoverage               `json:"platforms"`
	InboxSummary      inbox.MorningSummary             `json:"inbox_summary"`
	DailyBrief        intelligence.DailyMarketingBrief `json:"daily_brief"`
	CreatorSummary    *CreatorDashboardSummary         `json:"creator_summary,omitempty"`
	TopBarriers       []intelligence.InsightItem       `json:"top_barriers,omitempty"`
	TopDemand         []intelligence.InsightItem       `json:"top_demand,omitempty"`
	CustomerJourney   []intelligence.JourneyStage      `json:"customer_journey,omitempty"`
	TopTrends         []intelligence.TrendSignal       `json:"top_trends,omitempty"`
	IndonesianSignals intelligence.IndonesianSummary   `json:"indonesian_signals"`
	UpcomingIDEvents  []indo.LocalCampaignEvent        `json:"upcoming_id_events,omitempty"`
	Pipeline          PipelineSummary                  `json:"pipeline"`
}

// BuildCommandDashboard aggregates workspace-wide local intelligence into a single v4.0 command view.
func BuildCommandDashboard(st *store.Store, workspaceID string, now time.Time) (CommandDashboard, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	wsList, _ := st.ListWorkspaces(true)
	wsName := "Default Workspace"
	profileMode := store.ProfileModeBrand
	brandHandle := ""
	for _, w := range wsList {
		if w.ID == workspaceID {
			wsName = w.Name
			profileMode = store.NormalizeProfileMode(w.ProfileMode)
			brandHandle = strings.TrimPrefix(strings.TrimSpace(w.BrandHandle), "@")
			break
		}
	}

	snaps, err := st.ListSnapshots(workspaceID, "")
	if err != nil {
		return CommandDashboard{}, err
	}
	snapIDs := make([]string, 0, len(snaps))
	platMap := map[string]*PlatformCoverage{}
	for _, s := range snaps {
		snapIDs = append(snapIDs, s.ID)
		plat := "instagram"
		if s.FieldProvenance != nil && strings.TrimSpace(s.FieldProvenance["platform"]) != "" {
			plat = strings.ToLower(strings.TrimSpace(s.FieldProvenance["platform"]))
		}
		pc, ok := platMap[plat]
		if !ok {
			pc = &PlatformCoverage{Platform: plat}
			platMap[plat] = pc
		}
		pc.SnapshotCount++
		pc.CommentCount += s.CollectedCount
	}
	var platforms []PlatformCoverage
	for _, pc := range platMap {
		platforms = append(platforms, *pc)
	}
	sort.Slice(platforms, func(i, j int) bool {
		return platforms[i].CommentCount > platforms[j].CommentCount
	})

	comments, _, _ := st.LoadDeduplicatedComments(workspaceID, snapIDs)
	termsRows, _ := st.ListBrandTerminology(workspaceID)
	customTerms := make([]indo.CustomTerm, 0, len(termsRows))
	for _, t := range termsRows {
		customTerms = append(customTerms, indo.CustomTerm{
			ID: t.ID, Term: t.Term, CanonicalMeaning: t.CanonicalMeaning, Kind: t.Kind, SentimentHint: t.SentimentHint,
		})
	}

	inboxSum, _ := inbox.ComputeMorningSummary(st, workspaceID, now)
	mi := intelligence.AnalyzeMarketingIntelligence(comments, customTerms, nil)
	trends := intelligence.AnalyzeTrends(comments, customTerms)
	brief := intelligence.GenerateDailyBrief(inboxSum, mi, trends, now)

	calItems, _ := st.ListEditorialCalendarItems(workspaceID, "all")
	calStages := map[string]int{}
	var upcomingCal []store.EditorialCalendarItem
	todayStr := now.Format("2006-01-02")
	for _, it := range calItems {
		calStages[it.ApprovalStage]++
		if it.ApprovalStage != "published" && (it.ScheduledDate == "" || it.ScheduledDate >= todayStr) {
			upcomingCal = append(upcomingCal, it)
		}
	}
	if len(upcomingCal) > 5 {
		upcomingCal = upcomingCal[:5]
	}

	ugcItems, _ := st.ListUGCAssets(workspaceID, "all")
	ugcGranted, ugcPublished := 0, 0
	for _, u := range ugcItems {
		if u.PermissionStatus == "granted" {
			ugcGranted++
		}
		if u.PublishingStatus == "published" {
			ugcPublished++
		}
	}

	exps, _ := st.ListExperiments(workspaceID, "all")
	activeExp, doneExp := 0, 0
	for _, e := range exps {
		if e.Status == "running" || e.Status == "planned" {
			activeExp++
		} else if e.Status == "completed" {
			doneExp++
		}
	}

	kols, _ := st.ListKOLShortlist(workspaceID, "")
	watches, _ := st.ListWatchRules(workspaceID)
	activeWatches := 0
	for _, w := range watches {
		if w.Enabled && !w.Paused {
			activeWatches++
		}
	}
	alerts, _ := st.ListAlerts(workspaceID, true)

	topBarriers := mi.PurchaseBarriers
	if len(topBarriers) > 4 {
		topBarriers = topBarriers[:4]
	}
	topDemand := mi.UnmetDemand
	if len(topDemand) > 4 {
		topDemand = topDemand[:4]
	}
	topTrends := trends.EmergingTrends
	if len(topTrends) > 6 {
		topTrends = topTrends[:6]
	}

	events := indo.LocalCampaignCalendar(now)
	if len(events) > 6 {
		events = events[:6]
	}

	var creatorSummary *CreatorDashboardSummary
	if profileMode == store.ProfileModeCreator {
		cs := buildCreatorDashboardSummary(st, workspaceID, brandHandle, snaps, comments, inboxSum, now)
		creatorSummary = &cs
		inboxSum.Greeting = cs.Greeting
	}

	return CommandDashboard{
		WorkspaceName:     wsName,
		ProfileMode:       profileMode,
		GeneratedAt:       now.UTC().Format(time.RFC3339),
		TotalSnapshots:    len(snaps),
		TotalComments:     len(comments),
		Platforms:         platforms,
		InboxSummary:      inboxSum,
		DailyBrief:        brief,
		CreatorSummary:    creatorSummary,
		TopBarriers:       topBarriers,
		TopDemand:         topDemand,
		CustomerJourney:   mi.CustomerJourney,
		TopTrends:         topTrends,
		IndonesianSignals: mi.IndonesianSignals,
		UpcomingIDEvents:  events,
		Pipeline: PipelineSummary{
			CalendarTotal:        len(calItems),
			CalendarByStage:      calStages,
			UpcomingDeadlines:    upcomingCal,
			UGCTotal:             len(ugcItems),
			UGCGranted:           ugcGranted,
			UGCPublished:         ugcPublished,
			ActiveExperiments:    activeExp,
			CompletedExperiments: doneExp,
			ShortlistedKOLs:      len(kols),
			ActiveWatchRules:     activeWatches,
			UnreadAlerts:         len(alerts),
		},
	}, nil
}

func buildCreatorDashboardSummary(
	st *store.Store,
	workspaceID, creatorHandle string,
	snaps []store.Snapshot,
	comments []models.Comment,
	inboxSum inbox.MorningSummary,
	now time.Time,
) CreatorDashboardSummary {
	hour := now.Hour()
	part := "Good morning"
	if hour >= 12 && hour < 17 {
		part = "Good afternoon"
	} else if hour >= 17 {
		part = "Good evening"
	}
	who := "Creator"
	if creatorHandle != "" {
		who = "@" + creatorHandle
	}

	substantive := 0
	praiseCount := 0
	requestCount := 0
	var topRequests []string
	userPosts := map[string]map[string]struct{}{}
	postAgg := map[string]*CreatorPostHighlight{}

	snapMeta := map[string]struct {
		label    string
		platform string
	}{}
	for _, s := range snaps {
		plat := "instagram"
		if s.FieldProvenance != nil && strings.TrimSpace(s.FieldProvenance["platform"]) != "" {
			plat = strings.ToLower(strings.TrimSpace(s.FieldProvenance["platform"]))
		}
		key := strings.TrimSpace(s.Shortcode)
		if key == "" {
			key = s.ID
		}
		snapMeta[key] = struct {
			label    string
			platform string
		}{label: s.Label, platform: plat}
	}

	for _, c := range comments {
		sc := strings.TrimSpace(c.PostShortcode)
		if sc == "" {
			sc = "general"
		}
		ph, ok := postAgg[sc]
		if !ok {
			meta := snapMeta[sc]
			label := meta.label
			if label == "" {
				label = sc
			}
			plat := meta.platform
			if plat == "" {
				plat = "instagram"
			}
			ph = &CreatorPostHighlight{Shortcode: sc, Label: label, Platform: plat}
			postAgg[sc] = ph
		}
		ph.TotalComments++
		ph.AvgLikes += float64(c.LikeCount)

		if isNoise, _ := analytics.ClassifyNoise(c.Text); !isNoise {
			substantive++
			ph.SubstantiveCount++
			if analytics.IsQuestion(c.Text) {
				ph.QuestionCount++
			}
			if analytics.IsSupportivePraise(c.Text) {
				praiseCount++
			}
			if creatorRequestRe.MatchString(c.Text) {
				requestCount++
				if len(topRequests) < 5 {
					txt := strings.TrimSpace(c.Text)
					if len(txt) > 160 {
						txt = txt[:160] + "..."
					}
					topRequests = append(topRequests, txt)
				}
			}
		}

		idKey, _ := store.ResolveCommentIdentity(c.UserID, c.Username)
		if idKey != "" {
			if userPosts[idKey] == nil {
				userPosts[idKey] = map[string]struct{}{}
			}
			userPosts[idKey][sc] = struct{}{}
		}
	}

	returningFans := 0
	for _, posts := range userPosts {
		if len(posts) >= 2 {
			returningFans++
		}
	}

	topPosts := make([]CreatorPostHighlight, 0, len(postAgg))
	for _, ph := range postAgg {
		if ph.TotalComments > 0 {
			ph.SubstantiveRatePct = math.Round(float64(ph.SubstantiveCount)*1000/float64(ph.TotalComments)) / 10
			ph.AvgLikes = math.Round(ph.AvgLikes*10/float64(ph.TotalComments)) / 10
		}
		topPosts = append(topPosts, *ph)
	}
	sort.Slice(topPosts, func(i, j int) bool {
		if topPosts[i].SubstantiveCount != topPosts[j].SubstantiveCount {
			return topPosts[i].SubstantiveCount > topPosts[j].SubstantiveCount
		}
		return topPosts[i].AvgLikes > topPosts[j].AvgLikes
	})
	if len(topPosts) > 5 {
		topPosts = topPosts[:5]
	}

	subRate := 0.0
	if len(comments) > 0 {
		subRate = math.Round(float64(substantive)*1000/float64(len(comments))) / 10
	}

	// Count creative fatigue alerts using existing Creative Lab
	fatigueAlerts := 0
	posts, _ := st.ListPosts(workspaceID)
	if len(posts) > 0 {
		lab := content.EvaluateCreativePerformance(posts, nil, comments)
		for _, f := range lab.FatigueSignals {
			if f.Status == "fatigued" || f.Status == "watch" {
				fatigueAlerts++
			}
		}
	}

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
	bms, _ := st.ListBusinessMetrics(workspaceID, "")
	metricInputs := make([]analytics.CreatorMetricInput, 0, len(bms))
	for _, m := range bms {
		metricInputs = append(metricInputs, analytics.CreatorMetricInput{
			PostShortcode: m.PostShortcode,
			MetricName:    m.MetricName,
			Value:         m.Value,
		})
	}
	eng := analytics.AnalyzeCreatorEngagement(comments, postInputs, metricInputs, creatorHandle)

	unanswered := inboxSum.UnansweredQuestions
	if unanswered == 0 {
		for _, ph := range postAgg {
			unanswered += ph.QuestionCount
		}
	}

	headline := fmt.Sprintf("Creator Mode · %d comments across %d post(s) · Depth %.1f/100 · %.1f%% substantive · %d returning superfans.",
		len(comments), len(topPosts), eng.ConversationDepthScore, subRate, returningFans)

	return CreatorDashboardSummary{
		Greeting:            fmt.Sprintf("%s, %s!", part, who),
		Headline:            headline,
		TotalPostsAnalyzed:  len(topPosts),
		SubstantiveRatePct:  subRate,
		UnansweredQuestions: unanswered,
		ViewerRequestCount:  requestCount,
		PraiseCount:         praiseCount,
		ReturningSuperfans:  returningFans,
		FatigueAlertCount:   fatigueAlerts,
		Engagement:          eng,
		TopPosts:            topPosts,
		TopRequests:         topRequests,
	}
}
