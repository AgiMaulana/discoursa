package campaigns

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/scope"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// GroupInput binds a creator or competitor group's posts, comments, metadata, annotations, and business metrics.
type GroupInput struct {
	GroupID     string                            `json:"group_id"`
	GroupName   string                            `json:"group_name"`
	Role        string                            `json:"role"` // "own_brand", "creator", "competitor"
	Posts       []store.Post                      `json:"posts,omitempty"`
	CampaignMap []store.CampaignPost              `json:"campaign_posts,omitempty"`
	Comments    []models.Comment                  `json:"comments"`
	Annotations map[string]store.StoredAnnotation `json:"annotations,omitempty"`
	Metrics     []store.BusinessMetric            `json:"metrics,omitempty"`
}

// SentimentCoverage summarizes AI sentiment without extrapolating sampled counts.
type SentimentCoverage struct {
	AnalyzedCount    int            `json:"analyzed_count"`
	SubstantiveCount int            `json:"substantive_count"`
	AICoveragePct    float64        `json:"ai_coverage_pct"`
	PolarityCounts   map[string]int `json:"polarity_counts,omitempty"`
	PositivePct      *float64       `json:"positive_pct,omitempty"`
	NegativePct      *float64       `json:"negative_pct,omitempty"`
	TopTopics        map[string]int `json:"top_topics,omitempty"`
}

// CostEfficiency summarizes traceable business metrics and unit economics with strict currency & N/A safety.
type CostEfficiency struct {
	Currency                       string   `json:"currency,omitempty"`
	CurrencyMixed                  bool     `json:"currency_mixed"`
	CurrenciesObserved             []string `json:"currencies_observed,omitempty"`
	AllocatedSpend                 *float64 `json:"allocated_spend,omitempty"`
	AdSpend                        *float64 `json:"ad_spend,omitempty"`
	AttributedRevenue              *float64 `json:"attributed_revenue,omitempty"`
	SuppliedReach                  *float64 `json:"supplied_reach,omitempty"`
	SuppliedImpressions            *float64 `json:"supplied_impressions,omitempty"`
	SuppliedConversions            *float64 `json:"supplied_conversions,omitempty"`
	SuppliedSales                  *float64 `json:"supplied_sales,omitempty"`
	CostPerIntentComment           *float64 `json:"cost_per_intent_comment,omitempty"`
	CostPerDistinctIntentCommenter *float64 `json:"cost_per_distinct_intent_commenter,omitempty"`
	CostPerSubstantiveComment      *float64 `json:"cost_per_substantive_comment,omitempty"`
	ROAS                           *float64 `json:"roas,omitempty"`
	ROASFormula                    string   `json:"roas_formula,omitempty"`
	RevenueReturnPct               *float64 `json:"revenue_return_pct,omitempty"`
	RevenueReturnFormula           string   `json:"revenue_return_formula,omitempty"`
	Caveats                        []string `json:"caveats,omitempty"`
}

// GroupComparisonRow holds reconciled audience, sentiment, public counter, and cost-efficiency metrics for a creator or competitor.
type GroupComparisonRow struct {
	analytics.CreatorBaselineRow
	Sentiment          SentimentCoverage           `json:"sentiment"`
	Cost               CostEfficiency              `json:"cost"`
	DuplicateExamples  []analytics.DuplicateSignal `json:"duplicate_examples,omitempty"`
	PublicPostLikes    *int                        `json:"public_post_likes,omitempty"`
	PublicPostViews    *int                        `json:"public_post_views,omitempty"`
	PublicPostPlays    *int                        `json:"public_post_plays,omitempty"`
	MetadataProvenance map[string]string           `json:"metadata_provenance,omitempty"`
}

// ContentPerformanceRow aggregates conversation quality by format, product, creative angle, or topic.
type ContentPerformanceRow struct {
	Dimension          string  `json:"dimension"` // "format", "product", "creative_angle", "topic"
	Value              string  `json:"value"`
	PostCount          int     `json:"post_count"`
	ObservedComments   int     `json:"observed_comments"`
	SubstantiveRatePct float64 `json:"substantive_rate_pct"`
	QuestionRatePct    float64 `json:"question_rate_pct"`
	IntentRatePct      float64 `json:"intent_rate_pct"`
	AvgCommentLikes    float64 `json:"avg_comment_likes"`
	VisiblePostLikes   *int    `json:"visible_post_likes,omitempty"`
	VisiblePostPlays   *int    `json:"visible_post_plays,omitempty"`
	SourceLabel        string  `json:"source_label"`
}

// CompetitorTopicRow compares topic prevalence across own brand and competitor groups.
type CompetitorTopicRow struct {
	Topic         string             `json:"topic"`
	GroupCounts   map[string]int     `json:"group_counts"`
	GroupSharePct map[string]float64 `json:"group_share_pct"`
	SampleQuotes  map[string]string  `json:"sample_quotes,omitempty"`
}

// BenchmarkMetricDelta reports aligned-window comparison with explicit N/A when baseline is absent.
type BenchmarkMetricDelta struct {
	Metric        string   `json:"metric"`
	BaselineValue *float64 `json:"baseline_value,omitempty"`
	CurrentValue  float64  `json:"current_value"`
	AbsoluteDelta *float64 `json:"absolute_delta,omitempty"`
	PercentDelta  *float64 `json:"percent_delta,omitempty"`
	Note          string   `json:"note,omitempty"`
}

// CampaignStrategyReport is the single backend contract for UI charts/tables and workbook export.
type CampaignStrategyReport struct {
	Scope              *scope.Info                     `json:"scope,omitempty"`
	MetricVersion      string                          `json:"metric_version"`
	Groups             []GroupComparisonRow            `json:"groups"`
	Overlap            analytics.AudienceOverlapReport `json:"overlap"`
	ContentPerformance []ContentPerformanceRow         `json:"content_performance"`
	CompetitorTopics   []CompetitorTopicRow            `json:"competitor_topics,omitempty"`
	CoverageWarnings   []string                        `json:"coverage_warnings,omitempty"`
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round1(v float64) float64 { return math.Round(v*10) / 10 }

func ptrFloat(v float64) *float64 { return &v }
func ptrInt(v int) *int           { return &v }

// ComputeCostEfficiency computes KOL/campaign unit economics with strict currency & collaboration deduplication.
func ComputeCostEfficiency(metrics []store.BusinessMetric, observedIntent, distinctIntentUsers, substantiveComments int) CostEfficiency {
	ce := CostEfficiency{}
	if len(metrics) == 0 {
		ce.Caveats = append(ce.Caveats, "No supplied business metrics for this scope; cost and ROI metrics are N/A.")
		return ce
	}

	currencies := map[string]bool{}
	seenCollabFees := map[string]bool{}
	var spendTotal, adSpendTotal, revenueTotal float64
	var hasSpend, hasAdSpend, hasRevenue bool
	var reachTotal, impTotal, convTotal, salesTotal float64
	var hasReach, hasImp, hasConv, hasSales bool

	for _, m := range metrics {
		name := strings.ToLower(strings.TrimSpace(m.MetricName))
		cur := strings.ToUpper(strings.TrimSpace(m.Currency))
		isMonetary := name == "collaboration_fee" || name == "campaign_spend" || name == "ad_spend" || name == "attributed_revenue" || name == "sales"
		if isMonetary && cur != "" {
			currencies[cur] = true
		}

		switch name {
		case "collaboration_fee":
			// Prevent double allocation when the same collaboration_id appears across multiple posts.
			if m.CollaborationID != "" {
				dedupKey := m.CollaborationID + "|" + m.CreatorLabel + "|" + fmt.Sprintf("%.2f", m.Value) + "|" + cur
				if seenCollabFees[dedupKey] {
					continue
				}
				seenCollabFees[dedupKey] = true
			}
			spendTotal += m.Value
			hasSpend = true
		case "campaign_spend":
			spendTotal += m.Value
			hasSpend = true
		case "ad_spend":
			adSpendTotal += m.Value
			spendTotal += m.Value
			hasAdSpend = true
			hasSpend = true
		case "attributed_revenue":
			revenueTotal += m.Value
			hasRevenue = true
		case "sales":
			salesTotal += m.Value
			hasSales = true
		case "reach":
			reachTotal += m.Value
			hasReach = true
		case "impressions":
			impTotal += m.Value
			hasImp = true
		case "conversions":
			convTotal += m.Value
			hasConv = true
		}
	}

	for c := range currencies {
		ce.CurrenciesObserved = append(ce.CurrenciesObserved, c)
	}
	sort.Strings(ce.CurrenciesObserved)

	if hasReach {
		ce.SuppliedReach = ptrFloat(round2(reachTotal))
	}
	if hasImp {
		ce.SuppliedImpressions = ptrFloat(round2(impTotal))
	}
	if hasConv {
		ce.SuppliedConversions = ptrFloat(round2(convTotal))
	}
	if hasSales {
		ce.SuppliedSales = ptrFloat(round2(salesTotal))
	}

	if len(ce.CurrenciesObserved) > 1 {
		ce.CurrencyMixed = true
		ce.Caveats = append(ce.Caveats, fmt.Sprintf("Mixed currencies (%s) cannot be aggregated without an explicit exchange rate; monetary unit economics are N/A.", strings.Join(ce.CurrenciesObserved, ", ")))
		return ce
	}
	if len(ce.CurrenciesObserved) == 1 {
		ce.Currency = ce.CurrenciesObserved[0]
	}

	if hasSpend {
		ce.AllocatedSpend = ptrFloat(round2(spendTotal))
		if observedIntent > 0 {
			ce.CostPerIntentComment = ptrFloat(round2(spendTotal / float64(observedIntent)))
		} else {
			ce.Caveats = append(ce.Caveats, "Cost per observed intent comment is N/A (0 observed intent comments).")
		}
		if distinctIntentUsers > 0 {
			ce.CostPerDistinctIntentCommenter = ptrFloat(round2(spendTotal / float64(distinctIntentUsers)))
		} else {
			ce.Caveats = append(ce.Caveats, "Cost per distinct intent commenter is N/A (0 distinct intent commenters).")
		}
		if substantiveComments > 0 {
			ce.CostPerSubstantiveComment = ptrFloat(round2(spendTotal / float64(substantiveComments)))
		} else {
			ce.Caveats = append(ce.Caveats, "Cost per substantive comment is N/A (0 substantive comments).")
		}
	}

	if hasAdSpend {
		ce.AdSpend = ptrFloat(round2(adSpendTotal))
	}
	if hasRevenue {
		ce.AttributedRevenue = ptrFloat(round2(revenueTotal))
		if hasAdSpend && adSpendTotal > 0 {
			ce.ROAS = ptrFloat(round2(revenueTotal / adSpendTotal))
			ce.ROASFormula = "attributed_revenue / ad_spend"
		} else if hasSpend && spendTotal > 0 {
			ce.ROAS = ptrFloat(round2(revenueTotal / spendTotal))
			ce.ROASFormula = "attributed_revenue / allocated_campaign_spend"
		}
		if hasSpend && spendTotal > 0 {
			ce.RevenueReturnPct = ptrFloat(round1(((revenueTotal - spendTotal) / spendTotal) * 100))
			ce.RevenueReturnFormula = "((attributed_revenue - campaign_spend) / campaign_spend) * 100 (revenue-based return; true profit requires margin inputs)"
		}
	}

	return ce
}

// EvaluateCampaignGroups computes creator/competitor comparisons, content performance, and cross-brand topic comparisons.
func EvaluateCampaignGroups(inputs []GroupInput, brandHandle string) CampaignStrategyReport {
	rep := CampaignStrategyReport{
		MetricVersion: analytics.MetricVersion,
	}
	if len(inputs) == 0 {
		return rep
	}

	commentGroups := make([]analytics.CommentGroup, len(inputs))
	for i, in := range inputs {
		commentGroups[i] = analytics.CommentGroup{
			ID:       in.GroupID,
			Name:     in.GroupName,
			Role:     in.Role,
			Comments: deduplicateCommentsByPostID(in.Comments),
		}
	}
	rep.Overlap = analytics.ComputeAudienceOverlap(commentGroups)
	baselines := analytics.ComputeBaselineCreatorComparison(commentGroups, brandHandle)

	var aiCoverageValues []float64
	var observedVolumes []int
	topicMap := map[string]*CompetitorTopicRow{}

	for i, in := range inputs {
		deduped := commentGroups[i].Comments
		base := baselines[i]
		observedVolumes = append(observedVolumes, base.ObservedComments)

		// AI Sentiment coverage (never extrapolated)
		sc := SentimentCoverage{
			SubstantiveCount: base.SubstantiveComments,
			PolarityCounts:   map[string]int{},
			TopTopics:        map[string]int{},
		}
		for _, c := range deduped {
			if ann, ok := in.Annotations[c.ID]; ok {
				sc.AnalyzedCount++
				sc.PolarityCounts[ann.Polarity]++
				for _, asp := range ann.Aspects {
					sc.TopTopics[asp]++
					recordTopic(topicMap, asp, in.GroupName, c.Text)
				}
			} else if isNoise, _ := analytics.ClassifyNoise(c.Text); !isNoise {
				// Deterministic shared topic taxonomy fallback when AI annotations are absent
				topic := inferDeterministicTopic(c.Text)
				if topic != "" {
					sc.TopTopics[topic]++
					recordTopic(topicMap, topic, in.GroupName, c.Text)
				}
			}
		}
		if sc.SubstantiveCount > 0 {
			sc.AICoveragePct = round1((float64(sc.AnalyzedCount) / float64(sc.SubstantiveCount)) * 100)
		}
		if sc.AnalyzedCount > 0 {
			pos := round1((float64(sc.PolarityCounts["positive"]) / float64(sc.AnalyzedCount)) * 100)
			neg := round1((float64(sc.PolarityCounts["negative"]) / float64(sc.AnalyzedCount)) * 100)
			sc.PositivePct = &pos
			sc.NegativePct = &neg
		}
		aiCoverageValues = append(aiCoverageValues, sc.AICoveragePct)

		// Public post counters (individually summed ONLY when observed; unavailable remains nil)
		var likesSum, viewsSum, playsSum int
		var hasLikes, hasViews, hasPlays bool
		prov := map[string]string{}
		for _, p := range in.Posts {
			if p.PublicLikeCount != nil {
				likesSum += *p.PublicLikeCount
				hasLikes = true
				prov["public_post_likes"] = "observed"
			}
			if p.PublicViewCount != nil {
				viewsSum += *p.PublicViewCount
				hasViews = true
				prov["public_post_views"] = "observed"
			}
			if p.PublicPlayCount != nil {
				playsSum += *p.PublicPlayCount
				hasPlays = true
				prov["public_post_plays"] = "observed"
			}
		}

		cost := ComputeCostEfficiency(in.Metrics, base.HeuristicIntentComments, base.DistinctIntentUsers, base.SubstantiveComments)
		row := GroupComparisonRow{
			CreatorBaselineRow: base,
			Sentiment:          sc,
			Cost:               cost,
			DuplicateExamples:  analytics.DetectDuplicates(deduped, 5),
			MetadataProvenance: prov,
		}
		if hasLikes {
			row.PublicPostLikes = ptrInt(likesSum)
		}
		if hasViews {
			row.PublicPostViews = ptrInt(viewsSum)
		}
		if hasPlays {
			row.PublicPostPlays = ptrInt(playsSum)
		}
		rep.Groups = append(rep.Groups, row)
	}

	// Highlight unequal collection or AI coverage across compared groups
	if len(observedVolumes) >= 2 {
		minV, maxV := observedVolumes[0], observedVolumes[0]
		for _, v := range observedVolumes[1:] {
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
		if maxV > 0 && minV*3 < maxV {
			rep.CoverageWarnings = append(rep.CoverageWarnings,
				fmt.Sprintf("Unequal comment volume across groups (min=%d, max=%d); compare rates carefully and avoid unweighted averages.", minV, maxV))
		}
	}
	if len(aiCoverageValues) >= 2 {
		minC, maxC := aiCoverageValues[0], aiCoverageValues[0]
		for _, c := range aiCoverageValues[1:] {
			if c < minC {
				minC = c
			}
			if c > maxC {
				maxC = c
			}
		}
		if maxC-minC >= 20 {
			rep.CoverageWarnings = append(rep.CoverageWarnings,
				fmt.Sprintf("Unequal AI annotation coverage across groups (%.1f%% vs %.1f%%); sentiment percentages reflect analyzed subsets only.", minC, maxC))
		}
	}

	// Compute competitor topic shares per group
	groupTotals := map[string]int{}
	for _, g := range rep.Groups {
		groupTotals[g.GroupName] = g.SubstantiveComments
	}
	for _, tr := range topicMap {
		for gName, cnt := range tr.GroupCounts {
			if denom := groupTotals[gName]; denom > 0 {
				tr.GroupSharePct[gName] = round1((float64(cnt) / float64(denom)) * 100)
			}
		}
		rep.CompetitorTopics = append(rep.CompetitorTopics, *tr)
	}
	sort.Slice(rep.CompetitorTopics, func(i, j int) bool {
		return rep.CompetitorTopics[i].Topic < rep.CompetitorTopics[j].Topic
	})

	rep.ContentPerformance = ComputeContentPerformance(inputs)
	return rep
}

func deduplicateCommentsByPostID(comments []models.Comment) []models.Comment {
	seen := make(map[string]bool, len(comments))
	out := make([]models.Comment, 0, len(comments))
	for _, c := range comments {
		key := c.PostShortcode + "|" + c.ID
		if c.ID != "" && seen[key] {
			continue
		}
		if c.ID != "" {
			seen[key] = true
		}
		out = append(out, c)
	}
	return out
}

func recordTopic(m map[string]*CompetitorTopicRow, topic, groupName, text string) {
	key := strings.ToLower(strings.TrimSpace(topic))
	if key == "" {
		return
	}
	tr, ok := m[key]
	if !ok {
		tr = &CompetitorTopicRow{
			Topic:         strings.TrimSpace(topic),
			GroupCounts:   map[string]int{},
			GroupSharePct: map[string]float64{},
			SampleQuotes:  map[string]string{},
		}
		m[key] = tr
	}
	tr.GroupCounts[groupName]++
	if tr.SampleQuotes[groupName] == "" && strings.TrimSpace(text) != "" {
		tr.SampleQuotes[groupName] = strings.TrimSpace(text)
	}
}

func inferDeterministicTopic(text string) string {
	switch {
	case analytics.IsPurchaseIntent(text):
		return "Pricing & Buying Intent"
	case analytics.IsRisk(text):
		return "Complaints & Support Risk"
	case analytics.IsQuestion(text):
		return "Product Questions"
	case analytics.IsSupportivePraise(text):
		return "Praise & Endorsement"
	default:
		return "General Discussion"
	}
}

// ComputeContentPerformance groups observed comments and visible post metrics by format, product, creative angle, and topic.
func ComputeContentPerformance(inputs []GroupInput) []ContentPerformanceRow {
	postBySC := map[string]store.Post{}
	cpBySC := map[string]store.CampaignPost{}
	commentsBySC := map[string][]models.Comment{}

	for _, in := range inputs {
		for _, p := range in.Posts {
			postBySC[p.Shortcode] = p
		}
		for _, cp := range in.CampaignMap {
			cpBySC[cp.Shortcode] = cp
		}
		for _, c := range deduplicateCommentsByPostID(in.Comments) {
			sc := c.PostShortcode
			if sc == "" {
				sc = "unassigned"
			}
			commentsBySC[sc] = append(commentsBySC[sc], c)
		}
	}

	type dimBucket struct {
		dim      string
		val      string
		posts    map[string]bool
		comments []models.Comment
		likes    int
		hasLikes bool
		plays    int
		hasPlays bool
	}
	buckets := map[string]*dimBucket{}
	addDim := func(dim, val, sc string, cs []models.Comment, p store.Post) {
		val = strings.TrimSpace(val)
		if val == "" {
			return
		}
		k := dim + ":" + strings.ToLower(val)
		b, ok := buckets[k]
		if !ok {
			b = &dimBucket{dim: dim, val: val, posts: map[string]bool{}}
			buckets[k] = b
		}
		if !b.posts[sc] {
			b.posts[sc] = true
			b.comments = append(b.comments, cs...)
			if p.PublicLikeCount != nil {
				b.likes += *p.PublicLikeCount
				b.hasLikes = true
			}
			if p.PublicPlayCount != nil {
				b.plays += *p.PublicPlayCount
				b.hasPlays = true
			}
		}
	}

	for sc, cs := range commentsBySC {
		p := postBySC[sc]
		cp := cpBySC[sc]
		fmtVal := p.Format
		if fmtVal == "" {
			fmtVal = "unknown"
		}
		addDim("format", fmtVal, sc, cs, p)
		if cp.ProductTag != "" {
			addDim("product", cp.ProductTag, sc, cs, p)
		}
		if cp.CreativeAngle != "" {
			addDim("creative_angle", cp.CreativeAngle, sc, cs, p)
		}
		if cp.TopicTag != "" {
			addDim("topic", cp.TopicTag, sc, cs, p)
		}
	}

	var rows []ContentPerformanceRow
	for _, b := range buckets {
		sum := analytics.ComputeAudienceSummary(b.comments, nil, "")
		totLikes := 0
		for _, c := range b.comments {
			totLikes += c.LikeCount
		}
		avgLikes := 0.0
		if len(b.comments) > 0 {
			avgLikes = round1(float64(totLikes) / float64(len(b.comments)))
		}
		row := ContentPerformanceRow{
			Dimension:          b.dim,
			Value:              b.val,
			PostCount:          len(b.posts),
			ObservedComments:   sum.ObservedComments,
			SubstantiveRatePct: sum.SubstantiveRatePct,
			QuestionRatePct:    sum.QuestionRatePct,
			IntentRatePct:      sum.HeuristicIntentRatePct,
			AvgCommentLikes:    avgLikes,
			SourceLabel:        "observed comments + visible public post counters",
		}
		if b.hasLikes {
			row.VisiblePostLikes = ptrInt(b.likes)
		}
		if b.hasPlays {
			row.VisiblePostPlays = ptrInt(b.plays)
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Dimension != rows[j].Dimension {
			return rows[i].Dimension < rows[j].Dimension
		}
		return rows[i].ObservedComments > rows[j].ObservedComments
	})
	return rows
}

// ComputeBenchmarkDelta compares current vs baseline audience metrics with explicit N/A when baseline is absent.
func ComputeBenchmarkDelta(current analytics.AudienceSummary, baseline *analytics.AudienceSummary) []BenchmarkMetricDelta {
	makeRow := func(name string, cur float64, base *float64) BenchmarkMetricDelta {
		d := BenchmarkMetricDelta{Metric: name, CurrentValue: cur, BaselineValue: base}
		if base == nil {
			d.Note = "Baseline unavailable (N/A)"
			return d
		}
		abs := round2(cur - *base)
		d.AbsoluteDelta = &abs
		if *base != 0 {
			pctVal := round1(((cur - *base) / *base) * 100)
			d.PercentDelta = &pctVal
		} else {
			d.Note = "Baseline is 0; percentage change is N/A"
		}
		return d
	}

	var bObs, bUsers, bSub, bIntent *float64
	if baseline != nil {
		bObs = ptrFloat(float64(baseline.ObservedComments))
		bUsers = ptrFloat(float64(baseline.IdentifiedUniqueCommenters))
		bSub = ptrFloat(baseline.SubstantiveRatePct)
		bIntent = ptrFloat(baseline.HeuristicIntentRatePct)
	}

	return []BenchmarkMetricDelta{
		makeRow("Observed Comments", float64(current.ObservedComments), bObs),
		makeRow("Identified Unique Commenters", float64(current.IdentifiedUniqueCommenters), bUsers),
		makeRow("Substantive Rate %", current.SubstantiveRatePct, bSub),
		makeRow("Buying Intent Rate %", current.HeuristicIntentRatePct, bIntent),
	}
}

// ExportCampaignStrategyWorkbook writes a reconciled multi-sheet XLSX workbook matching the Campaigns UI.
func ExportCampaignStrategyWorkbook(rep CampaignStrategyReport, outputPath string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(outputPath), ".xlsx") {
		outputPath += ".xlsx"
	}
	wb := excelize.NewFile()
	defer wb.Close()

	// Sheet 1: Creator & Cost Comparison
	const s1 = "Creator & KOL Comparison"
	_ = wb.SetSheetName(wb.GetSheetName(0), s1)
	headers1 := []string{
		"Group", "Role", "Posts", "Observed Comments", "Identified Users", "Substantive %",
		"Intent Comments", "Intent %", "Distinct Intent Users", "Currency", "Allocated Spend",
		"Cost / Intent Comment", "Cost / Distinct Intent User", "Cost / Substantive", "ROAS", "Revenue Return %",
	}
	for c, h := range headers1 {
		cell, _ := excelize.CoordinatesToCellName(c+1, 1)
		_ = wb.SetCellValue(s1, cell, h)
	}
	fmtOpt := func(p *float64) any {
		if p == nil {
			return "N/A"
		}
		return *p
	}
	for i, g := range rep.Groups {
		r := i + 2
		vals := []any{
			g.GroupName, g.Role, g.PostCount, g.ObservedComments, g.IdentifiedCommenters, g.SubstantiveRatePct,
			g.HeuristicIntentComments, g.HeuristicIntentRatePct, g.DistinctIntentUsers, g.Cost.Currency,
			fmtOpt(g.Cost.AllocatedSpend), fmtOpt(g.Cost.CostPerIntentComment),
			fmtOpt(g.Cost.CostPerDistinctIntentCommenter), fmtOpt(g.Cost.CostPerSubstantiveComment),
			fmtOpt(g.Cost.ROAS), fmtOpt(g.Cost.RevenueReturnPct),
		}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, r)
			_ = wb.SetCellValue(s1, cell, v)
		}
	}

	// Sheet 2: Content Performance
	const s2 = "Content Performance"
	_, _ = wb.NewSheet(s2)
	for c, h := range []string{"Dimension", "Value", "Posts", "Observed Comments", "Substantive %", "Question %", "Intent %", "Avg Comment Likes", "Source"} {
		cell, _ := excelize.CoordinatesToCellName(c+1, 1)
		_ = wb.SetCellValue(s2, cell, h)
	}
	for i, cp := range rep.ContentPerformance {
		r := i + 2
		vals := []any{cp.Dimension, cp.Value, cp.PostCount, cp.ObservedComments, cp.SubstantiveRatePct, cp.QuestionRatePct, cp.IntentRatePct, cp.AvgCommentLikes, cp.SourceLabel}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, r)
			_ = wb.SetCellValue(s2, cell, v)
		}
	}

	// Sheet 3: Competitor Topics
	const s3 = "Topic Comparison"
	_, _ = wb.NewSheet(s3)
	_ = wb.SetCellValue(s3, "A1", "Topic")
	for gIdx, g := range rep.Groups {
		cell, _ := excelize.CoordinatesToCellName(gIdx+2, 1)
		_ = wb.SetCellValue(s3, cell, g.GroupName+" (%)")
	}
	for i, tr := range rep.CompetitorTopics {
		r := i + 2
		_ = wb.SetCellValue(s3, fmt.Sprintf("A%d", r), tr.Topic)
		for gIdx, g := range rep.Groups {
			cell, _ := excelize.CoordinatesToCellName(gIdx+2, r)
			_ = wb.SetCellValue(s3, cell, tr.GroupSharePct[g.GroupName])
		}
	}

	if err := wb.SaveAs(outputPath); err != nil {
		return "", err
	}
	return outputPath, nil
}
