package campaigns

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// FraudFlag describes one suspicious engagement pattern flagged for human review.
type FraudFlag struct {
	Code        string   `json:"code"`     // "duplicate_comments", "high_noise_ratio", "coordinated_burst", "generic_fillers", "low_unique_ratio"
	Severity    string   `json:"severity"` // "high", "medium", "low"
	Title       string   `json:"title"`
	Detail      string   `json:"detail"`
	MetricValue float64  `json:"metric_value"`
	Samples     []string `json:"samples,omitempty"`
}

// KOLIntelligenceRow extends KOL evaluation with authenticity, incremental reach, message alignment, and renewal guidance.
type KOLIntelligenceRow struct {
	GroupID                     string      `json:"group_id"`
	CreatorName                 string      `json:"creator_name"`
	Role                        string      `json:"role"`
	TotalComments               int         `json:"total_comments"`
	UniqueCommenters            int         `json:"unique_commenters"`
	IncrementalUniqueCommenters int         `json:"incremental_unique_commenters"`
	IncrementalReachPct         float64     `json:"incremental_reach_pct"`
	MeaningfulComments          int         `json:"meaningful_comments"`
	MeaningfulRatePct           float64     `json:"meaningful_rate_pct"`
	BuyingIntentComments        int         `json:"buying_intent_comments"`
	BuyingIntentRatePct         float64     `json:"buying_intent_rate_pct"`
	AuthenticityScore           int         `json:"authenticity_score"`  // 0-100
	AuthenticityStatus          string      `json:"authenticity_status"` // "Clean", "Review Recommended", "High Suspicion"
	FraudFlags                  []FraudFlag `json:"fraud_flags,omitempty"`
	MessageAlignmentPct         float64     `json:"message_alignment_pct"`
	AllocatedSpend              *float64    `json:"allocated_spend,omitempty"`
	Currency                    string      `json:"currency,omitempty"`
	CostPerMeaningfulComment    *float64    `json:"cost_per_meaningful_comment,omitempty"`
	CostPerBuyingIntentComment  *float64    `json:"cost_per_buying_intent_comment,omitempty"`
	RenewalRecommendation       string      `json:"renewal_recommendation"` // "Renew", "Test Again", "Do Not Renew"
	RenewalRationale            string      `json:"renewal_rationale"`
	DisclosureCompliancePct     int         `json:"disclosure_compliance_pct"`
}

// BudgetAllocationRow is one creator's simulated allocation under a target campaign budget.
type BudgetAllocationRow struct {
	CreatorName           string  `json:"creator_name"`
	Tier                  string  `json:"tier,omitempty"`
	WeightPct             float64 `json:"weight_pct"`
	RecommendedBudget     float64 `json:"recommended_budget"`
	Currency              string  `json:"currency"`
	AuthenticityScore     int     `json:"authenticity_score"`
	ProjectedMeaningful   int     `json:"projected_meaningful_comments"`
	ProjectedBuyingIntent int     `json:"projected_buying_intent_comments"`
	EstCostPerIntent      float64 `json:"est_cost_per_intent"`
	Rationale             string  `json:"rationale"`
}

// BudgetSimulationResult summarizes a simulated KOL budget allocation plan.
type BudgetSimulationResult struct {
	TotalBudget              float64               `json:"total_budget"`
	Currency                 string                `json:"currency"`
	Allocations              []BudgetAllocationRow `json:"allocations"`
	TotalProjectedMeaningful int                   `json:"total_projected_meaningful"`
	TotalProjectedIntent     int                   `json:"total_projected_intent"`
	BlendedCostPerIntent     float64               `json:"blended_cost_per_intent"`
	AssumptionsNote          string                `json:"assumptions_note"`
}

// VariantMetrics captures A/B performance metrics for one experiment arm.
type VariantMetrics struct {
	Label              string   `json:"label"`
	Shortcodes         []string `json:"shortcodes"`
	TotalComments      int      `json:"total_comments"`
	SubstantiveCount   int      `json:"substantive_count"`
	SubstantiveRatePct float64  `json:"substantive_rate_pct"`
	IntentCount        int      `json:"intent_count"`
	IntentRatePct      float64  `json:"intent_rate_pct"`
	PraiseCount        int      `json:"praise_count"`
	PraiseRatePct      float64  `json:"praise_rate_pct"`
	QuestionCount      int      `json:"question_count"`
	QuestionRatePct    float64  `json:"question_rate_pct"`
	AvgLikes           float64  `json:"avg_likes"`
}

// ExperimentEvaluation compares Variant A and Variant B for a CampaignExperiment.
type ExperimentEvaluation struct {
	Experiment      store.CampaignExperiment `json:"experiment"`
	VariantA        VariantMetrics           `json:"variant_a"`
	VariantB        VariantMetrics           `json:"variant_b"`
	PrimaryMetric   string                   `json:"primary_metric"`
	ValueA          float64                  `json:"value_a"`
	ValueB          float64                  `json:"value_b"`
	LiftPct         float64                  `json:"lift_pct"`
	SuggestedWinner string                   `json:"suggested_winner"` // "Variant A", "Variant B", "Tie / Inconclusive"
	Confidence      string                   `json:"confidence"`       // "High", "Medium", "Low"
	Summary         string                   `json:"summary"`
}

var genericFillerSet = map[string]bool{
	"nice": true, "good": true, "cool": true, "wow": true, "love": true, "great": true,
	"keren": true, "mantap": true, "bagus": true, "mantul": true, "first": true, "pertama": true,
	"hadir": true, "up": true, "next": true, "ok": true, "oke": true, "yes": true,
}

// EvaluateKOLIntelligence runs authenticity/fraud indicators, incremental unique reach, message alignment,
// unit economics, disclosure compliance, and renewal recommendations across creator groups.
func EvaluateKOLIntelligence(
	groups []GroupInput,
	targetMessages []string,
	shortlist []store.KOLShortlistItem,
) []KOLIntelligenceRow {
	if len(groups) == 0 {
		return nil
	}

	// Build global user appearances per group to calculate incremental unique reach
	userToGroups := map[string]map[string]bool{}
	groupUsers := map[string]map[string]bool{}
	for _, g := range groups {
		uSet := map[string]bool{}
		for _, c := range g.Comments {
			uk := analytics.NormalizeHandle(c.Username)
			if uk == "" {
				uk = c.UserID
			}
			if uk == "" {
				continue
			}
			uSet[uk] = true
			if userToGroups[uk] == nil {
				userToGroups[uk] = map[string]bool{}
			}
			userToGroups[uk][g.GroupID] = true
		}
		groupUsers[g.GroupID] = uSet
	}

	shortByKey := map[string]store.KOLShortlistItem{}
	for _, s := range shortlist {
		if h := analytics.NormalizeHandle(s.CreatorHandle); h != "" {
			shortByKey[h] = s
		}
		if l := strings.ToLower(strings.TrimSpace(s.DisplayLabel)); l != "" {
			shortByKey[l] = s
		}
	}

	var cleanedMsgs []string
	for _, m := range targetMessages {
		if t := strings.ToLower(strings.TrimSpace(m)); t != "" {
			cleanedMsgs = append(cleanedMsgs, t)
		}
	}

	var rows []KOLIntelligenceRow
	for _, g := range groups {
		total := len(g.Comments)
		uSet := groupUsers[g.GroupID]
		uniqueUsers := len(uSet)
		incrementalUsers := 0
		for uk := range uSet {
			if len(userToGroups[uk]) == 1 {
				incrementalUsers++
			}
		}
		incPct := 0.0
		if uniqueUsers > 0 {
			incPct = round1(float64(incrementalUsers) / float64(uniqueUsers) * 100)
		}

		substantive := 0
		noise := 0
		intent := 0
		distinctIntent := map[string]bool{}
		msgAligned := 0
		genericCount := 0
		var timestamps []int64

		for _, c := range g.Comments {
			if c.CreatedAtTimestamp > 0 {
				timestamps = append(timestamps, c.CreatedAtTimestamp)
			}
			if isN, _ := analytics.ClassifyNoise(c.Text); isN {
				noise++
				continue
			}
			substantive++
			normTxt := strings.ToLower(strings.Trim(strings.TrimSpace(c.Text), ".,!?:;"))
			if genericFillerSet[normTxt] || len(strings.Fields(normTxt)) == 1 && len(normTxt) <= 6 {
				genericCount++
			}
			if analytics.IsPurchaseIntent(c.Text) {
				intent++
				if uk := analytics.NormalizeHandle(c.Username); uk != "" {
					distinctIntent[uk] = true
				}
			}
			for _, msg := range cleanedMsgs {
				if strings.Contains(normTxt, msg) {
					msgAligned++
					break
				}
			}
		}

		// Authenticity & Fraud Indicators (for human review)
		score := 100
		var flags []FraudFlag

		// 1. Repetitive / duplicate comments across accounts
		dups := analytics.DetectDuplicates(g.Comments, 5)
		dupCommentTotal := 0
		var dupSamples []string
		for _, d := range dups {
			if d.UniqueUsers >= 2 || d.Count >= 3 {
				dupCommentTotal += d.Count
				dupSamples = append(dupSamples, fmt.Sprintf("%q (%dx, %d users)", d.SampleText, d.Count, d.UniqueUsers))
			}
		}
		if total >= 5 && dupCommentTotal > 0 {
			dupPct := round1(float64(dupCommentTotal) / float64(total) * 100)
			if dupPct >= 20 {
				score -= 30
				flags = append(flags, FraudFlag{
					Code: "duplicate_comments", Severity: "high",
					Title:       "Repetitive / Copy-Paste Comment Cluster",
					Detail:      fmt.Sprintf("%.1f%% of comments repeat identical phrasing across accounts — review for pod/bot activity.", dupPct),
					MetricValue: dupPct, Samples: dupSamples,
				})
			} else if dupPct >= 10 {
				score -= 15
				flags = append(flags, FraudFlag{
					Code: "duplicate_comments", Severity: "medium",
					Title:       "Moderate Duplicate Comment Repetition",
					Detail:      fmt.Sprintf("%.1f%% of comments share identical text.", dupPct),
					MetricValue: dupPct, Samples: dupSamples,
				})
			}
		}

		// 2. High emoji-only / spam / noise ratio
		noisePct := 0.0
		if total > 0 {
			noisePct = round1(float64(noise) / float64(total) * 100)
		}
		if total >= 5 && noisePct >= 55 {
			score -= 25
			flags = append(flags, FraudFlag{
				Code: "high_noise_ratio", Severity: "high",
				Title:       "High Low-Signal / Emoji-Only / Spam Ratio",
				Detail:      fmt.Sprintf("%.1f%% of comments are emoji-only, tag-only, or spam patterns.", noisePct),
				MetricValue: noisePct,
			})
		} else if total >= 5 && noisePct >= 35 {
			score -= 10
			flags = append(flags, FraudFlag{
				Code: "high_noise_ratio", Severity: "medium",
				Title:       "Elevated Noise Comment Ratio",
				Detail:      fmt.Sprintf("%.1f%% of comments contain minimal substantive feedback.", noisePct),
				MetricValue: noisePct,
			})
		}

		// 3. Generic one-word filler comments
		if substantive >= 5 {
			genPct := round1(float64(genericCount) / float64(substantive) * 100)
			if genPct >= 45 {
				score -= 18
				flags = append(flags, FraudFlag{
					Code: "generic_fillers", Severity: "medium",
					Title:       "High Generic Filler Rate",
					Detail:      fmt.Sprintf("%.1f%% of substantive comments are generic 1-word praise ('nice', 'keren', 'mantap').", genPct),
					MetricValue: genPct,
				})
			}
		}

		// 4. Coordinated timestamp burst detection (5-minute window)
		if len(timestamps) >= 8 {
			sort.Slice(timestamps, func(i, j int) bool { return timestamps[i] < timestamps[j] })
			maxBurst := 0
			left := 0
			for right := range timestamps {
				for timestamps[right]-timestamps[left] > 300 {
					left++
				}
				if right-left+1 > maxBurst {
					maxBurst = right - left + 1
				}
			}
			burstPct := round1(float64(maxBurst) / float64(len(timestamps)) * 100)
			if maxBurst >= 6 && burstPct >= 50 && (timestamps[len(timestamps)-1]-timestamps[0]) > 1800 {
				score -= 22
				flags = append(flags, FraudFlag{
					Code: "coordinated_burst", Severity: "high",
					Title:       "Coordinated 5-Minute Comment Burst",
					Detail:      fmt.Sprintf("%d comments (%.1f%%) arrived within a single 5-minute window — check for engagement pod or automated burst.", maxBurst, burstPct),
					MetricValue: burstPct,
				})
			}
		}

		if score < 0 {
			score = 0
		}
		authStatus := "Clean"
		if score < 60 {
			authStatus = "High Suspicion"
		} else if score < 80 {
			authStatus = "Review Recommended"
		}

		ce := ComputeCostEfficiency(g.Metrics, intent, len(distinctIntent), substantive)

		meaningfulPct := 0.0
		intentPct := 0.0
		alignPct := 0.0
		if total > 0 {
			meaningfulPct = round1(float64(substantive) / float64(total) * 100)
		}
		if substantive > 0 {
			intentPct = round1(float64(intent) / float64(substantive) * 100)
			if len(cleanedMsgs) > 0 {
				alignPct = round1(float64(msgAligned) / float64(substantive) * 100)
			}
		}

		// Disclosure compliance from shortlist if matched
		discPct := 0
		if sh, ok := shortByKey[analytics.NormalizeHandle(g.GroupName)]; ok {
			discPct = computeDisclosurePct(sh)
		} else if sh, ok := shortByKey[strings.ToLower(strings.TrimSpace(g.GroupName))]; ok {
			discPct = computeDisclosurePct(sh)
		}

		// Renewal Recommendation
		renewal, rationale := recommendRenewal(score, intentPct, meaningfulPct, alignPct, len(cleanedMsgs) > 0, ce)

		rows = append(rows, KOLIntelligenceRow{
			GroupID:                     g.GroupID,
			CreatorName:                 g.GroupName,
			Role:                        g.Role,
			TotalComments:               total,
			UniqueCommenters:            uniqueUsers,
			IncrementalUniqueCommenters: incrementalUsers,
			IncrementalReachPct:         incPct,
			MeaningfulComments:          substantive,
			MeaningfulRatePct:           meaningfulPct,
			BuyingIntentComments:        intent,
			BuyingIntentRatePct:         intentPct,
			AuthenticityScore:           score,
			AuthenticityStatus:          authStatus,
			FraudFlags:                  flags,
			MessageAlignmentPct:         alignPct,
			AllocatedSpend:              ce.AllocatedSpend,
			Currency:                    ce.Currency,
			CostPerMeaningfulComment:    ce.CostPerSubstantiveComment,
			CostPerBuyingIntentComment:  ce.CostPerIntentComment,
			RenewalRecommendation:       renewal,
			RenewalRationale:            rationale,
			DisclosureCompliancePct:     discPct,
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].AuthenticityScore != rows[j].AuthenticityScore {
			return rows[i].AuthenticityScore > rows[j].AuthenticityScore
		}
		return rows[i].BuyingIntentRatePct > rows[j].BuyingIntentRatePct
	})
	return rows
}

func computeDisclosurePct(s store.KOLShortlistItem) int {
	n := 0
	if s.DisclosureAdTag {
		n++
	}
	if s.DisclosurePaidPartner {
		n++
	}
	if s.DisclosureClaimsChecked {
		n++
	}
	if s.DisclosureBriefApproved {
		n++
	}
	return n * 25
}

func recommendRenewal(authScore int, intentPct, meaningfulPct, alignPct float64, hasTargetMsg bool, ce CostEfficiency) (string, string) {
	if authScore < 60 {
		return "Do Not Renew", fmt.Sprintf("Authenticity score is low (%d/100) with suspicious engagement patterns flagged for review.", authScore)
	}
	if authScore >= 80 && intentPct >= 15 && meaningfulPct >= 60 {
		extra := ""
		if hasTargetMsg && alignPct >= 20 {
			extra = fmt.Sprintf(" Strong message recall (%.1f%%).", alignPct)
		}
		if ce.CostPerIntentComment != nil {
			extra += fmt.Sprintf(" Cost/intent: %s %.0f.", ce.Currency, *ce.CostPerIntentComment)
		}
		return "Renew", fmt.Sprintf("High authenticity (%d/100), strong buying intent (%.1f%%), and %.1f%% meaningful engagement.%s", authScore, intentPct, meaningfulPct, extra)
	}
	if meaningfulPct >= 45 && authScore >= 65 {
		return "Test Again", fmt.Sprintf("Solid authenticity (%d/100) and %.1f%% meaningful comments, but buying intent (%.1f%%) can improve with tighter CTA/offer.", authScore, meaningfulPct, intentPct)
	}
	return "Do Not Renew", fmt.Sprintf("Low meaningful comment quality (%.1f%%) and limited buying intent (%.1f%%).", meaningfulPct, intentPct)
}

// SimulateBudgetAllocation allocates a total campaign budget across evaluated/shortlisted KOLs
// weighted by authenticity, buying intent, incremental reach, and historical cost efficiency.
func SimulateBudgetAllocation(
	totalBudget float64,
	currency string,
	kols []KOLIntelligenceRow,
	shortlist []store.KOLShortlistItem,
) BudgetSimulationResult {
	if currency == "" {
		currency = "IDR"
	}
	res := BudgetSimulationResult{
		TotalBudget: totalBudget,
		Currency:    currency,
	}
	if totalBudget <= 0 {
		res.AssumptionsNote = "Provide a positive total budget to run the KOL allocation simulation."
		return res
	}

	type candidate struct {
		name           string
		tier           string
		authScore      int
		scoreWeight    float64
		costPerMeaning float64
		costPerIntent  float64
		rationale      string
	}

	var cands []candidate
	seen := map[string]bool{}
	for _, k := range kols {
		if k.AuthenticityScore < 55 {
			continue // Exclude high-suspicion creators from automatic budget allocation
		}
		seen[strings.ToLower(k.CreatorName)] = true
		w := (float64(k.AuthenticityScore) / 100.0) * (1.0 + k.BuyingIntentRatePct/25.0 + k.IncrementalReachPct/100.0)
		if w < 0.2 {
			w = 0.2
		}
		cpm := 25000.0
		cpi := 85000.0
		if currency != "IDR" {
			cpm = 2.0
			cpi = 7.0
		}
		if k.CostPerMeaningfulComment != nil && *k.CostPerMeaningfulComment > 0 {
			cpm = *k.CostPerMeaningfulComment
		}
		if k.CostPerBuyingIntentComment != nil && *k.CostPerBuyingIntentComment > 0 {
			cpi = *k.CostPerBuyingIntentComment
		}
		cands = append(cands, candidate{
			name: k.CreatorName, authScore: k.AuthenticityScore, scoreWeight: w,
			costPerMeaning: cpm, costPerIntent: cpi,
			rationale: fmt.Sprintf("Authenticity %d/100 · %.1f%% intent · %.0f%% incremental reach", k.AuthenticityScore, k.BuyingIntentRatePct, k.IncrementalReachPct),
		})
	}

	// Include shortlisted creators not yet in scraped groups using estimated fees
	for _, sh := range shortlist {
		if sh.RenewalDecision == "do_not_renew" {
			continue
		}
		key := strings.ToLower(sh.DisplayLabel)
		if seen[key] {
			continue
		}
		cpm := 30000.0
		cpi := 100000.0
		if currency != "IDR" {
			cpm = 2.5
			cpi = 8.5
		}
		cands = append(cands, candidate{
			name: sh.DisplayLabel, tier: sh.Tier, authScore: 80, scoreWeight: 1.0,
			costPerMeaning: cpm, costPerIntent: cpi,
			rationale: fmt.Sprintf("Shortlisted %s creator (benchmark estimate until post data collected)", sh.Tier),
		})
	}

	if len(cands) == 0 {
		res.AssumptionsNote = "No eligible creators found (evaluate campaign posts or add creators to the KOL Shortlist first)."
		return res
	}

	totalWeight := 0.0
	for _, c := range cands {
		totalWeight += c.scoreWeight
	}

	for _, c := range cands {
		share := c.scoreWeight / totalWeight
		alloc := math.Round(totalBudget * share)
		projMeaning := int(math.Round(alloc / math.Max(c.costPerMeaning, 1)))
		projIntent := int(math.Round(alloc / math.Max(c.costPerIntent, 1)))
		res.TotalProjectedMeaningful += projMeaning
		res.TotalProjectedIntent += projIntent
		res.Allocations = append(res.Allocations, BudgetAllocationRow{
			CreatorName:           c.name,
			Tier:                  c.tier,
			WeightPct:             round1(share * 100),
			RecommendedBudget:     alloc,
			Currency:              currency,
			AuthenticityScore:     c.authScore,
			ProjectedMeaningful:   projMeaning,
			ProjectedBuyingIntent: projIntent,
			EstCostPerIntent:      round2(c.costPerIntent),
			Rationale:             c.rationale,
		})
	}
	sort.Slice(res.Allocations, func(i, j int) bool {
		return res.Allocations[i].RecommendedBudget > res.Allocations[j].RecommendedBudget
	})
	if res.TotalProjectedIntent > 0 {
		res.BlendedCostPerIntent = round2(totalBudget / float64(res.TotalProjectedIntent))
	}
	res.AssumptionsNote = "Weighted by authenticity score, buying-intent rate, and incremental unique commenter reach; creators scoring <55 authenticity are excluded."
	return res
}

// EvaluateExperiment computes A/B metrics, lift, confidence, and suggested winner for a CampaignExperiment.
func EvaluateExperiment(exp store.CampaignExperiment, comments []models.Comment) ExperimentEvaluation {
	aSet := map[string]bool{}
	for _, sc := range exp.VariantAShortcodes {
		aSet[strings.TrimSpace(sc)] = true
	}
	bSet := map[string]bool{}
	for _, sc := range exp.VariantBShortcodes {
		bSet[strings.TrimSpace(sc)] = true
	}

	var aComments, bComments []models.Comment
	for _, c := range comments {
		if aSet[c.PostShortcode] {
			aComments = append(aComments, c)
		}
		if bSet[c.PostShortcode] {
			bComments = append(bComments, c)
		}
	}

	va := computeVariantMetrics(exp.VariantALabel, exp.VariantAShortcodes, aComments)
	vb := computeVariantMetrics(exp.VariantBLabel, exp.VariantBShortcodes, bComments)

	metric := exp.PrimaryMetric
	if metric == "" {
		metric = "intent_rate"
	}
	valA := pickVariantMetric(va, metric)
	valB := pickVariantMetric(vb, metric)

	lift := 0.0
	if valA > 0 {
		lift = round1(((valB - valA) / valA) * 100)
	} else if valB > 0 {
		lift = 100
	}

	minSample := va.TotalComments
	if vb.TotalComments < minSample {
		minSample = vb.TotalComments
	}
	conf := "Low"
	if minSample >= 50 {
		conf = "High"
	} else if minSample >= 15 {
		conf = "Medium"
	}

	winner := "Tie / Inconclusive"
	if va.TotalComments > 0 && vb.TotalComments > 0 {
		if math.Abs(valB-valA) >= 2.0 || (metric == "avg_likes" && math.Abs(valB-valA) >= 0.5) {
			if valB > valA {
				winner = vb.Label
			} else {
				winner = va.Label
			}
		}
	}

	summary := fmt.Sprintf("%s (%.1f, n=%d) vs %s (%.1f, n=%d) on %s — %s (%+.1f%% lift, %s confidence).",
		va.Label, valA, va.TotalComments, vb.Label, valB, vb.TotalComments, metric, winner, lift, conf)

	return ExperimentEvaluation{
		Experiment:      exp,
		VariantA:        va,
		VariantB:        vb,
		PrimaryMetric:   metric,
		ValueA:          valA,
		ValueB:          valB,
		LiftPct:         lift,
		SuggestedWinner: winner,
		Confidence:      conf,
		Summary:         summary,
	}
}

func computeVariantMetrics(label string, shortcodes []string, list []models.Comment) VariantMetrics {
	vm := VariantMetrics{
		Label:         label,
		Shortcodes:    shortcodes,
		TotalComments: len(list),
	}
	if len(list) == 0 {
		return vm
	}
	likes := 0
	for _, c := range list {
		likes += c.LikeCount
		if isN, _ := analytics.ClassifyNoise(c.Text); isN {
			continue
		}
		vm.SubstantiveCount++
		if analytics.IsPurchaseIntent(c.Text) {
			vm.IntentCount++
		}
		if analytics.IsSupportivePraise(c.Text) {
			vm.PraiseCount++
		}
		if analytics.IsQuestion(c.Text) {
			vm.QuestionCount++
		}
	}
	vm.SubstantiveRatePct = round1(float64(vm.SubstantiveCount) / float64(len(list)) * 100)
	if vm.SubstantiveCount > 0 {
		vm.IntentRatePct = round1(float64(vm.IntentCount) / float64(vm.SubstantiveCount) * 100)
		vm.PraiseRatePct = round1(float64(vm.PraiseCount) / float64(vm.SubstantiveCount) * 100)
		vm.QuestionRatePct = round1(float64(vm.QuestionCount) / float64(vm.SubstantiveCount) * 100)
	}
	vm.AvgLikes = round1(float64(likes) / float64(len(list)))
	return vm
}

func pickVariantMetric(vm VariantMetrics, metric string) float64 {
	switch metric {
	case "substantive_rate":
		return vm.SubstantiveRatePct
	case "praise_rate":
		return vm.PraiseRatePct
	case "question_rate":
		return vm.QuestionRatePct
	case "avg_likes":
		return vm.AvgLikes
	default:
		return vm.IntentRatePct
	}
}
