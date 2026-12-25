package intelligence

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/inbox"
	"github.com/AgiMaulana/discoursa/internal/indo"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/scope"
)

// TrendSignal represents an emerging topic, slang term, request, or risk gaining momentum.
type TrendSignal struct {
	Term               string            `json:"term"`
	Kind               string            `json:"kind"` // "topic", "slang", "request", "marketplace", "risk"
	RecentCount        int               `json:"recent_count"`
	BaselineCount      int               `json:"baseline_count"`
	TotalCount         int               `json:"total_count"`
	MomentumPct        float64           `json:"momentum_pct"`
	MomentumLabel      string            `json:"momentum_label"` // "surging", "rising", "steady", "cooling"
	SampleSize         int               `json:"sample_size"`
	Confidence         string            `json:"confidence"`
	Explanation        string            `json:"explanation"`
	SupportingComments []EvidenceComment `json:"supporting_comments,omitempty"`
}

// TrendRadarReport aggregates emerging conversations across recent vs baseline windows.
type TrendRadarReport struct {
	Scope              *scope.Info   `json:"scope,omitempty"`
	SampleSize         int           `json:"sample_size"`
	RecentWindowSize   int           `json:"recent_window_size"`
	BaselineWindowSize int           `json:"baseline_window_size"`
	EmergingTrends     []TrendSignal `json:"emerging_trends"`
	RisingSlang        []TrendSignal `json:"rising_slang"`
	RecurringRequests  []TrendSignal `json:"recurring_requests"`
	CoverageNote       string        `json:"coverage_note"`
}

// DailyBriefAction is a prioritized next step in the Daily Marketing Brief.
type DailyBriefAction struct {
	Priority string `json:"priority"` // "P0", "P1", "P2"
	Area     string `json:"area"`     // "Community", "Risk", "Content", "Campaign", "Calendar"
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

// DailyMarketingBrief is the executive morning digest for the marketing team.
type DailyMarketingBrief struct {
	Scope              *scope.Info               `json:"scope,omitempty"`
	BriefDate          string                    `json:"brief_date"`
	Title              string                    `json:"title"`
	Headline           string                    `json:"headline"`
	InboxSummary       inbox.MorningSummary      `json:"inbox_summary"`
	TopTrends          []TrendSignal             `json:"top_trends,omitempty"`
	EmergingRisks      []InsightItem             `json:"emerging_risks,omitempty"`
	TopOpportunities   []InsightItem             `json:"top_opportunities,omitempty"`
	UpcomingIDMoments  []indo.LocalCampaignEvent `json:"upcoming_id_moments,omitempty"`
	RecommendedActions []DailyBriefAction        `json:"recommended_actions"`
	Markdown           string                    `json:"markdown"`
}

var trendStopwords = map[string]bool{
	"yang": true, "dan": true, "ini": true, "itu": true, "untuk": true, "dengan": true,
	"dari": true, "atau": true, "pada": true, "juga": true, "akan": true, "bisa": true,
	"sudah": true, "udah": true, "belum": true, "kalau": true, "kalo": true, "banget": true,
	"bgt": true, "kak": true, "min": true, "aku": true, "kamu": true, "kita": true,
	"nya": true, "nih": true, "sih": true, "dong": true, "deh": true, "yah": true,
	"the": true, "and": true, "for": true, "this": true, "that": true, "with": true,
	"have": true, "from": true, "your": true, "about": true, "just": true, "very": true,
	"really": true, "please": true, "thanks": true, "thank": true, "you": true, "are": true,
	"kakak": true, "buat": true, "jadi": true, "lagi": true, "ada": true, "sama": true,
	"tapi": true, "buatnya": true, "mau": true, "pengen": true, "beli": true, "harga": true,
}

// AnalyzeTrends splits comments into baseline vs recent windows and detects emerging topics, slang, and requests.
func AnalyzeTrends(comments []models.Comment, customTerms []indo.CustomTerm) TrendRadarReport {
	var substantive []models.Comment
	for _, c := range comments {
		if isNoise, _ := analytics.ClassifyNoise(c.Text); !isNoise {
			substantive = append(substantive, c)
		}
	}
	rep := TrendRadarReport{
		SampleSize: len(substantive),
	}
	if len(substantive) == 0 {
		rep.CoverageNote = "No substantive comments available yet for trend detection."
		return rep
	}

	// Sort chronologically by timestamp (fallback to input order)
	sorted := make([]models.Comment, len(substantive))
	copy(sorted, substantive)
	hasTS := false
	for _, c := range sorted {
		if c.CreatedAtTimestamp > 0 {
			hasTS = true
			break
		}
	}
	if hasTS {
		sort.SliceStable(sorted, func(i, j int) bool {
			return sorted[i].CreatedAtTimestamp < sorted[j].CreatedAtTimestamp
		})
	}

	split := len(sorted) / 2
	if split == 0 {
		split = len(sorted)
	}
	baseline := sorted[:split]
	recent := sorted[split:]
	if len(recent) == 0 {
		recent = baseline
		baseline = nil
	}
	rep.BaselineWindowSize = len(baseline)
	rep.RecentWindowSize = len(recent)

	// 1. Emerging topics (unigram + bigram frequency delta)
	type termBucket struct {
		baseCount int
		recCount  int
		evidence  []models.Comment
	}
	topicMap := map[string]*termBucket{}
	addWindow := func(list []models.Comment, isRecent bool) {
		for _, c := range list {
			seenInComment := map[string]bool{}
			words := extractCleanWords(c.Text)
			for i, w := range words {
				if !trendStopwords[w] && len(w) >= 4 {
					seenInComment[w] = true
				}
				if i+1 < len(words) {
					w2 := words[i+1]
					if !trendStopwords[w] && !trendStopwords[w2] && len(w) >= 3 && len(w2) >= 3 {
						seenInComment[w+" "+w2] = true
					}
				}
			}
			for term := range seenInComment {
				b, ok := topicMap[term]
				if !ok {
					b = &termBucket{}
					topicMap[term] = b
				}
				if isRecent {
					b.recCount++
				} else {
					b.baseCount++
				}
				b.evidence = append(b.evidence, c)
			}
		}
	}
	addWindow(baseline, false)
	addWindow(recent, true)

	for term, b := range topicMap {
		total := b.baseCount + b.recCount
		if total < 2 {
			continue
		}
		momPct, momLabel := computeMomentum(b.baseCount, b.recCount, len(baseline), len(recent))
		conf, _ := confidenceFromSample(total, len(substantive))
		kind := "topic"
		if analytics.IsRisk(term) {
			kind = "risk"
		}
		rep.EmergingTrends = append(rep.EmergingTrends, TrendSignal{
			Term:               term,
			Kind:               kind,
			RecentCount:        b.recCount,
			BaselineCount:      b.baseCount,
			TotalCount:         total,
			MomentumPct:        momPct,
			MomentumLabel:      momLabel,
			SampleSize:         len(substantive),
			Confidence:         conf,
			Explanation:        fmt.Sprintf("Mentioned %d times recently vs %d in baseline (%+.0f%% momentum).", b.recCount, b.baseCount, momPct),
			SupportingComments: topEvidence(b.evidence, 3),
		})
	}
	sortTrends(rep.EmergingTrends)
	if len(rep.EmergingTrends) > 15 {
		rep.EmergingTrends = rep.EmergingTrends[:15]
	}

	// 2. Rising Indonesian slang & marketplace terms
	slangMap := map[string]*termBucket{}
	slangDesc := map[string]string{}
	scanSlang := func(list []models.Comment, isRecent bool) {
		for _, c := range list {
			ind := indo.AnalyzeComment(c.Text, customTerms)
			for _, sl := range ind.MatchedSlang {
				b, ok := slangMap[sl.Term]
				if !ok {
					b = &termBucket{}
					slangMap[sl.Term] = b
					slangDesc[sl.Term] = sl.Meaning
				}
				if isRecent {
					b.recCount++
				} else {
					b.baseCount++
				}
				b.evidence = append(b.evidence, c)
			}
		}
	}
	scanSlang(baseline, false)
	scanSlang(recent, true)

	for term, b := range slangMap {
		total := b.baseCount + b.recCount
		momPct, momLabel := computeMomentum(b.baseCount, b.recCount, len(baseline), len(recent))
		conf, _ := confidenceFromSample(total, len(substantive))
		rep.RisingSlang = append(rep.RisingSlang, TrendSignal{
			Term:               term,
			Kind:               "slang",
			RecentCount:        b.recCount,
			BaselineCount:      b.baseCount,
			TotalCount:         total,
			MomentumPct:        momPct,
			MomentumLabel:      momLabel,
			SampleSize:         len(substantive),
			Confidence:         conf,
			Explanation:        slangDesc[term],
			SupportingComments: topEvidence(b.evidence, 3),
		})
	}
	sortTrends(rep.RisingSlang)
	if len(rep.RisingSlang) > 12 {
		rep.RisingSlang = rep.RisingSlang[:12]
	}

	// 3. Recurring requests (unmet demand momentum)
	for _, d := range demandDefs {
		var baseHits, recHits int
		var ev []models.Comment
		for _, c := range baseline {
			if d.re.MatchString(c.Text) {
				baseHits++
				ev = append(ev, c)
			}
		}
		for _, c := range recent {
			if d.re.MatchString(c.Text) {
				recHits++
				ev = append(ev, c)
			}
		}
		total := baseHits + recHits
		if total == 0 {
			continue
		}
		momPct, momLabel := computeMomentum(baseHits, recHits, len(baseline), len(recent))
		conf, _ := confidenceFromSample(total, len(substantive))
		rep.RecurringRequests = append(rep.RecurringRequests, TrendSignal{
			Term:               d.label,
			Kind:               "request",
			RecentCount:        recHits,
			BaselineCount:      baseHits,
			TotalCount:         total,
			MomentumPct:        momPct,
			MomentumLabel:      momLabel,
			SampleSize:         len(substantive),
			Confidence:         conf,
			Explanation:        d.summary(total, round1(float64(total)/float64(len(substantive))*100)),
			SupportingComments: topEvidence(ev, 3),
		})
	}
	sortTrends(rep.RecurringRequests)

	rep.CoverageNote = fmt.Sprintf("Compared %d recent comments against %d baseline comments across %d total substantive comments.", len(recent), len(baseline), len(substantive))
	return rep
}

func computeMomentum(baseCount, recCount, baseTotal, recTotal int) (float64, string) {
	if baseTotal == 0 {
		if recCount >= 3 {
			return 100, "surging"
		}
		return 50, "rising"
	}
	baseRate := float64(baseCount) / float64(maxInt(baseTotal, 1))
	recRate := float64(recCount) / float64(maxInt(recTotal, 1))
	if baseRate == 0 {
		if recCount >= 2 {
			return 100, "surging"
		}
		return 50, "rising"
	}
	pct := round1(((recRate - baseRate) / baseRate) * 100)
	switch {
	case pct >= 50:
		return pct, "surging"
	case pct >= 15:
		return pct, "rising"
	case pct <= -20:
		return pct, "cooling"
	default:
		return pct, "steady"
	}
}

func sortTrends(list []TrendSignal) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].RecentCount != list[j].RecentCount {
			return list[i].RecentCount > list[j].RecentCount
		}
		if list[i].MomentumPct != list[j].MomentumPct {
			return list[i].MomentumPct > list[j].MomentumPct
		}
		return list[i].Term < list[j].Term
	})
}

func extractCleanWords(text string) []string {
	var out []string
	for _, raw := range strings.Fields(strings.ToLower(text)) {
		clean := strings.Trim(raw, ".,?!\"'()[]{}@#/:;-_~*+=<>")
		if len(clean) >= 3 && !strings.HasPrefix(raw, "@") && !strings.HasPrefix(raw, "http") {
			out = append(out, clean)
		}
	}
	return out
}

// GenerateDailyBrief builds a morning marketing intelligence digest combining inbox priorities,
// trend radar, emerging risks, unmet demand, and upcoming Indonesian campaign calendar moments.
func GenerateDailyBrief(
	inboxSum inbox.MorningSummary,
	mi MarketingIntelligenceReport,
	trends TrendRadarReport,
	now time.Time,
) DailyMarketingBrief {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	dateStr := now.Format("2006-01-02")

	var upcoming []indo.LocalCampaignEvent
	for _, ev := range indo.LocalCampaignCalendar(now) {
		if ev.Status == "active" || ev.Status == "upcoming_soon" || (ev.DaysUntil >= 0 && ev.DaysUntil <= 30) {
			upcoming = append(upcoming, ev)
		}
	}
	if len(upcoming) > 4 {
		upcoming = upcoming[:4]
	}

	var topTrends []TrendSignal
	for _, tr := range trends.EmergingTrends {
		if tr.MomentumLabel == "surging" || tr.MomentumLabel == "rising" {
			topTrends = append(topTrends, tr)
		}
	}
	if len(topTrends) == 0 && len(trends.EmergingTrends) > 0 {
		topTrends = trends.EmergingTrends
	}
	if len(topTrends) > 5 {
		topTrends = topTrends[:5]
	}

	var risks []InsightItem
	if mi.IndonesianSignals.SarcasmCount > 0 {
		conf, sc := confidenceFromSample(mi.IndonesianSignals.SarcasmCount, mi.SubstantiveComments)
		risks = append(risks, InsightItem{
			Key:                "sarcasm_complaints",
			Label:              "Sarcastic Dissatisfaction Detected",
			Summary:            fmt.Sprintf("%d sarcastic comment(s) flagged where praise masks product or delivery failure.", mi.IndonesianSignals.SarcasmCount),
			Count:              mi.IndonesianSignals.SarcasmCount,
			SampleSize:         mi.SubstantiveComments,
			Confidence:         conf,
			ConfidenceScore:    sc,
			SupportingComments: mi.IndonesianSignals.SarcasmExamples,
		})
	}
	if len(mi.CompetitorSwitching) > 0 {
		risks = append(risks, mi.CompetitorSwitching[0])
	}
	if mi.PricingPerception.TrendDirection == "worsening" {
		risks = append(risks, InsightItem{
			Key:        "pricing_pushback",
			Label:      "Rising Price Objections",
			Summary:    mi.PricingPerception.Headline,
			Count:      mi.PricingPerception.PriceMentionCount,
			SampleSize: mi.SubstantiveComments,
			Confidence: mi.PricingPerception.Confidence,
		})
	}

	var opps []InsightItem
	opps = append(opps, mi.UnmetDemand...)
	if len(mi.PurchaseBarriers) > 0 {
		opps = append(opps, mi.PurchaseBarriers[0])
	}
	if len(opps) > 4 {
		opps = opps[:4]
	}

	var actions []DailyBriefAction
	if inboxSum.ReputationRisks > 0 || inboxSum.ComplaintsAwaiting > 0 {
		actions = append(actions, DailyBriefAction{
			Priority: "P0",
			Area:     "Community",
			Title:    fmt.Sprintf("Clear %d reputation risks & %d complaints awaiting response", inboxSum.ReputationRisks, inboxSum.ComplaintsAwaiting),
			Detail:   fmt.Sprintf("%d conversation(s) are overdue SLA. Review AI-drafted empathetic replies in Community Inbox and approve before posting.", inboxSum.OverdueConversations),
		})
	}
	if inboxSum.PotentialCustomers > 0 {
		actions = append(actions, DailyBriefAction{
			Priority: "P0",
			Area:     "Community",
			Title:    fmt.Sprintf("Convert %d warm potential customers", inboxSum.PotentialCustomers),
			Detail:   "Reply with direct Shopee/Tokopedia/TikTok Shop links or approved variant guidance while intent is fresh.",
		})
	}
	if len(mi.PurchaseBarriers) > 0 {
		topB := mi.PurchaseBarriers[0]
		actions = append(actions, DailyBriefAction{
			Priority: "P1",
			Area:     "Content",
			Title:    fmt.Sprintf("Address top purchase barrier: %s", topB.Label),
			Detail:   topB.Summary + " Turn this into a pinned FAQ, Reel hook, or Story highlight.",
		})
	}
	if inboxSum.TestimonialOpps > 0 {
		actions = append(actions, DailyBriefAction{
			Priority: "P1",
			Area:     "Content",
			Title:    fmt.Sprintf("Request UGC permission on %d testimonial opportunities", inboxSum.TestimonialOpps),
			Detail:   "Promote high-praise comments into UGC Management and ask creators for repost/paid-ad rights.",
		})
	}
	if len(upcoming) > 0 {
		ev := upcoming[0]
		actions = append(actions, DailyBriefAction{
			Priority: "P2",
			Area:     "Calendar",
			Title:    fmt.Sprintf("Prepare for %s (%s)", ev.Name, ev.StartDate),
			Detail:   strings.Join(ev.PlaybookTips, " "),
		})
	}
	if len(actions) == 0 {
		actions = append(actions, DailyBriefAction{
			Priority: "P2",
			Area:     "Community",
			Title:    "Inbox is clear — sync fresh post snapshots or schedule this week's editorial slots",
			Detail:   "Use Collect or Listening to refresh active campaign posts and update Trend Radar.",
		})
	}

	headline := fmt.Sprintf(
		"%d open priorities (%d complaints, %d warm buyers, %d risks) · %d rising trends across %d substantive comments.",
		inboxSum.TotalOpen, inboxSum.ComplaintsAwaiting, inboxSum.PotentialCustomers,
		inboxSum.ReputationRisks, len(topTrends), mi.SubstantiveComments,
	)

	brief := DailyMarketingBrief{
		BriefDate:          dateStr,
		Title:              "Daily Marketing Brief — " + dateStr,
		Headline:           headline,
		InboxSummary:       inboxSum,
		TopTrends:          topTrends,
		EmergingRisks:      risks,
		TopOpportunities:   opps,
		UpcomingIDMoments:  upcoming,
		RecommendedActions: actions,
	}
	brief.Markdown = RenderDailyBriefMarkdown(brief)
	return brief
}

// RenderDailyBriefMarkdown formats a DailyMarketingBrief for Slack, Notion, or stakeholder sharing.
func RenderDailyBriefMarkdown(b DailyMarketingBrief) string {
	var sb strings.Builder
	sb.WriteString("# " + b.Title + "\n\n")
	sb.WriteString("> " + b.Headline + "\n\n")
	sb.WriteString("## Today's Community Priorities\n")
	sb.WriteString(fmt.Sprintf("- Complaints awaiting response: **%d**\n", b.InboxSummary.ComplaintsAwaiting))
	sb.WriteString(fmt.Sprintf("- Potential customers: **%d**\n", b.InboxSummary.PotentialCustomers))
	sb.WriteString(fmt.Sprintf("- Unanswered product questions: **%d**\n", b.InboxSummary.UnansweredQuestions))
	sb.WriteString(fmt.Sprintf("- Testimonial opportunities: **%d**\n", b.InboxSummary.TestimonialOpps))
	sb.WriteString(fmt.Sprintf("- Emerging reputation risks: **%d**\n", b.InboxSummary.ReputationRisks))
	sb.WriteString(fmt.Sprintf("- Response rate: **%.1f%%** · Avg response time: **%s** · Overdue: **%d**\n\n",
		b.InboxSummary.ResponseRatePct, b.InboxSummary.AvgResponseTimeLabel, b.InboxSummary.OverdueConversations))

	if len(b.TopTrends) > 0 {
		sb.WriteString("## Trend Radar Movers\n")
		for _, tr := range b.TopTrends {
			sb.WriteString(fmt.Sprintf("- **%s** (%s, %+.0f%%) — %s\n", tr.Term, strings.ToUpper(tr.MomentumLabel), tr.MomentumPct, tr.Explanation))
		}
		sb.WriteString("\n")
	}

	if len(b.RecommendedActions) > 0 {
		sb.WriteString("## Recommended Actions\n")
		for _, act := range b.RecommendedActions {
			sb.WriteString(fmt.Sprintf("- **[%s · %s] %s** — %s\n", act.Priority, act.Area, act.Title, act.Detail))
		}
		sb.WriteString("\n")
	}

	if len(b.UpcomingIDMoments) > 0 {
		sb.WriteString("## Upcoming Indonesian Campaign Calendar\n")
		for _, ev := range b.UpcomingIDMoments {
			sb.WriteString(fmt.Sprintf("- **%s** (%s) — %s\n", ev.Name, ev.StartDate, strings.Join(ev.PlaybookTips, " ")))
		}
	}
	return sb.String()
}
