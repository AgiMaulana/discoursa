package dashboard

import (
	"sort"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/inbox"
	"github.com/AgiMaulana/discoursa/internal/indo"
	"github.com/AgiMaulana/discoursa/internal/intelligence"
	"github.com/AgiMaulana/discoursa/internal/store"
)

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

// CommandDashboard is the unified v4.0 marketing intelligence overview payload.
type CommandDashboard struct {
	WorkspaceName     string                           `json:"workspace_name"`
	GeneratedAt       string                           `json:"generated_at"`
	TotalSnapshots    int                              `json:"total_snapshots"`
	TotalComments     int                              `json:"total_comments"`
	Platforms         []PlatformCoverage               `json:"platforms"`
	InboxSummary      inbox.MorningSummary             `json:"inbox_summary"`
	DailyBrief        intelligence.DailyMarketingBrief `json:"daily_brief"`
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
	for _, w := range wsList {
		if w.ID == workspaceID {
			wsName = w.Name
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

	return CommandDashboard{
		WorkspaceName:     wsName,
		GeneratedAt:       now.UTC().Format(time.RFC3339),
		TotalSnapshots:    len(snaps),
		TotalComments:     len(comments),
		Platforms:         platforms,
		InboxSummary:      inboxSum,
		DailyBrief:        brief,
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
