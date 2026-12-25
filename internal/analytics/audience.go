package analytics

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/AgiMaulana/discoursa/internal/models"
)

// CommentGroup is a named set of deduplicated comments belonging to a creator, post, or dataset.
type CommentGroup struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Role     string           `json:"role,omitempty"` // "own_brand", "creator", "competitor", "dataset"
	Comments []models.Comment `json:"comments"`
}

// AudienceSummary captures deterministic audience intelligence KPIs and data coverage.
type AudienceSummary struct {
	MetricVersion              string              `json:"metric_version"`
	ClassifierVersion          string              `json:"classifier_version"`
	ObservedComments           int                 `json:"observed_comments"`
	SubstantiveComments        int                 `json:"substantive_comments"`
	SubstantiveRatePct         float64             `json:"substantive_rate_pct"`
	NoiseComments              int                 `json:"noise_comments"`
	NoiseBreakdown             map[string]int      `json:"noise_breakdown"`
	QuestionComments           int                 `json:"question_comments"`
	QuestionRatePct            float64             `json:"question_rate_pct"`
	HeuristicIntentComments    int                 `json:"heuristic_intent_comments"`
	HeuristicIntentRatePct     float64             `json:"heuristic_intent_rate_pct"`
	DistinctIntentCommenters   int                 `json:"distinct_intent_commenters"`
	RiskComments               int                 `json:"risk_comments"`
	RiskRatePct                float64             `json:"risk_rate_pct"`
	VerifiedComments           int                 `json:"verified_comments"`
	IdentifiedUniqueCommenters int                 `json:"identified_unique_commenters"`
	ResolvedByIDComments       int                 `json:"resolved_by_id_comments"`
	ResolvedByHandleComments   int                 `json:"resolved_by_handle_comments"`
	UnresolvedIdentityComments int                 `json:"unresolved_identity_comments"`
	AmbiguousHandles           []string            `json:"ambiguous_handles,omitempty"`
	IdentityCoveragePct        float64             `json:"identity_coverage_pct"`
	BaselineSelected           bool                `json:"baseline_selected"`
	BaselineUniqueCommenters   int                 `json:"baseline_unique_commenters,omitempty"`
	ReturningCommenters        *int                `json:"returning_commenters,omitempty"`
	ReturningRatePct           *float64            `json:"returning_rate_pct,omitempty"`
	ReturningCommenterList     []ResolvedCommenter `json:"returning_commenter_list,omitempty"`
	DuplicateSignals           []DuplicateSignal   `json:"duplicate_signals,omitempty"`
	CoverageNotes              []string            `json:"coverage_notes,omitempty"`
}

// OverlapPair summarizes audience intersection between two groups.
type OverlapPair struct {
	GroupAID         string              `json:"group_a_id"`
	GroupAName       string              `json:"group_a_name"`
	GroupACommenters int                 `json:"group_a_commenters"`
	GroupBID         string              `json:"group_b_id"`
	GroupBName       string              `json:"group_b_name"`
	GroupBCommenters int                 `json:"group_b_commenters"`
	SharedCount      int                 `json:"shared_count"`
	UnionCount       int                 `json:"union_count"`
	JaccardPct       float64             `json:"jaccard_pct"`
	PctOfGroupA      float64             `json:"pct_of_group_a"`
	PctOfGroupB      float64             `json:"pct_of_group_b"`
	SharedUsers      []ResolvedCommenter `json:"shared_users,omitempty"`
	UniqueToA        []ResolvedCommenter `json:"unique_to_a,omitempty"`
	UniqueToB        []ResolvedCommenter `json:"unique_to_b,omitempty"`
}

// AudienceOverlapReport holds the pairwise matrix and group identity coverage disclosures.
type AudienceOverlapReport struct {
	MetricVersion    string         `json:"metric_version"`
	GroupNames       []string       `json:"group_names"`
	GroupSizes       map[string]int `json:"group_sizes"`
	Pairs            []OverlapPair  `json:"pairs"`
	AmbiguousHandles []string       `json:"ambiguous_handles,omitempty"`
	UnresolvedRows   int            `json:"unresolved_rows"`
	CoverageNotes    []string       `json:"coverage_notes,omitempty"`
}

// AdvocateCandidate represents a repeat supportive commenter discovered for human review.
type AdvocateCandidate struct {
	ResolvedCommenter
	SupportiveComments int      `json:"supportive_comments"`
	DistinctPosts      int      `json:"distinct_posts"`
	EvidenceQuotes     []string `json:"evidence_quotes"`
}

// CreatorBaselineRow summarizes observed audience & conversation quality per creator/group.
type CreatorBaselineRow struct {
	GroupID                 string   `json:"group_id"`
	GroupName               string   `json:"group_name"`
	Role                    string   `json:"role,omitempty"`
	PostCount               int      `json:"post_count"`
	ObservedComments        int      `json:"observed_comments"`
	IdentifiedCommenters    int      `json:"identified_commenters"`
	IdentityCoveragePct     float64  `json:"identity_coverage_pct"`
	SubstantiveComments     int      `json:"substantive_comments"`
	SubstantiveRatePct      float64  `json:"substantive_rate_pct"`
	QuestionComments        int      `json:"question_comments"`
	QuestionRatePct         float64  `json:"question_rate_pct"`
	HeuristicIntentComments int      `json:"heuristic_intent_comments"`
	HeuristicIntentRatePct  float64  `json:"heuristic_intent_rate_pct"`
	DistinctIntentUsers     int      `json:"distinct_intent_users"`
	RiskComments            int      `json:"risk_comments"`
	VerifiedVoices          int      `json:"verified_voices"`
	TotalLikes              int      `json:"total_likes"`
	AvgLikes                float64  `json:"avg_likes"`
	DuplicateSignalCount    int      `json:"duplicate_signal_count"`
	PeerOverlapJaccardAvg   *float64 `json:"peer_overlap_jaccard_avg,omitempty"`
}

// LabelOverride lets human review confirm, correct, or exclude a heuristic classification for one comment.
type LabelOverride struct {
	Excluded  bool
	Corrected *bool
}

func applyLabelOverride(original bool, ov LabelOverride, present bool) (effective bool, excluded bool) {
	if !present {
		return original, false
	}
	if ov.Excluded {
		return false, true
	}
	if ov.Corrected != nil {
		return *ov.Corrected, false
	}
	return original, false
}

// ComputeAudienceSummary computes all deterministic audience metrics for a dataset and optional baseline period.
func ComputeAudienceSummary(currentComments []models.Comment, baselineComments []models.Comment, brandHandle string) AudienceSummary {
	return ComputeAudienceSummaryWithOverrides(currentComments, baselineComments, brandHandle, nil)
}

// ComputeAudienceSummaryWithOverrides applies human review overrides (keyed "commentID|category")
// before counting heuristic labels, exposing the effect of corrections/exclusions on aggregates.
func ComputeAudienceSummaryWithOverrides(currentComments []models.Comment, baselineComments []models.Comment, brandHandle string, overrides map[string]LabelOverride) AudienceSummary {
	brand := NormalizeHandle(brandHandle)
	res := ResolveIdentities(currentComments)

	sum := AudienceSummary{
		MetricVersion:              MetricVersion,
		ClassifierVersion:          ClassifierVersion,
		ObservedComments:           len(currentComments),
		NoiseBreakdown:             map[string]int{},
		IdentifiedUniqueCommenters: len(res.Commenters),
		ResolvedByIDComments:       res.ResolvedByID,
		ResolvedByHandleComments:   res.ResolvedByHandle,
		UnresolvedIdentityComments: res.UnresolvedComments,
		AmbiguousHandles:           res.AmbiguousHandles,
		IdentityCoveragePct:        res.IdentityCoveragePct,
	}

	intentUsers := make(map[string]struct{})
	for _, c := range currentComments {
		if c.IsVerified {
			sum.VerifiedComments++
		}
		isNoise, reason := ClassifyNoise(c.Text)
		noiseOV, noiseOK := overrides[c.ID+"|noise"]
		noiseEff, _ := applyLabelOverride(isNoise, noiseOV, noiseOK)
		if noiseEff {
			sum.NoiseComments++
			sum.NoiseBreakdown[reason]++
			continue
		}
		sum.SubstantiveComments++
		qOV, qOK := overrides[c.ID+"|question"]
		if qEff, _ := applyLabelOverride(IsQuestion(c.Text), qOV, qOK); qEff {
			sum.QuestionComments++
		}
		if brand == "" || NormalizeHandle(c.Username) != brand {
			iOV, iOK := overrides[c.ID+"|buying_intent"]
			if iEff, _ := applyLabelOverride(IsPurchaseIntent(c.Text), iOV, iOK); iEff {
				sum.HeuristicIntentComments++
				if ident := res.CommentToIdentity[c.ID]; ident != "" {
					intentUsers[ident] = struct{}{}
				}
			}
			rOV, rOK := overrides[c.ID+"|risk"]
			if rEff, _ := applyLabelOverride(IsRisk(c.Text), rOV, rOK); rEff {
				sum.RiskComments++
			}
		}
	}

	sum.SubstantiveRatePct = pct(sum.SubstantiveComments, sum.ObservedComments)
	sum.QuestionRatePct = pct(sum.QuestionComments, sum.ObservedComments)
	sum.HeuristicIntentRatePct = pct(sum.HeuristicIntentComments, sum.ObservedComments)
	sum.DistinctIntentCommenters = len(intentUsers)
	sum.RiskRatePct = pct(sum.RiskComments, sum.ObservedComments)
	sum.DuplicateSignals = DetectDuplicates(currentComments, 15)

	if len(res.AmbiguousHandles) > 0 {
		sum.CoverageNotes = append(sum.CoverageNotes,
			fmt.Sprintf("%d handle(s) matched conflicting user IDs and were excluded from handle-only matching.", len(res.AmbiguousHandles)))
	}
	if res.UnresolvedComments > 0 {
		sum.CoverageNotes = append(sum.CoverageNotes,
			fmt.Sprintf("%d comment(s) had unresolved commenter identity (%.1f%% identity coverage).", res.UnresolvedComments, res.IdentityCoveragePct))
	}

	// Returning commenters vs explicitly selected baseline (using unified resolution across both sets so handle->ID links align).
	if len(baselineComments) > 0 {
		sum.BaselineSelected = true
		combined := make([]models.Comment, 0, len(baselineComments)+len(currentComments))
		combined = append(combined, baselineComments...)
		combined = append(combined, currentComments...)
		unified := ResolveIdentities(combined)

		baseSet := make(map[string]struct{})
		for _, c := range baselineComments {
			if k := unified.CommentToIdentity[c.ID]; k != "" {
				baseSet[k] = struct{}{}
			}
		}
		curSet := make(map[string]struct{})
		for _, c := range currentComments {
			if k := unified.CommentToIdentity[c.ID]; k != "" {
				curSet[k] = struct{}{}
			}
		}
		sum.BaselineUniqueCommenters = len(baseSet)
		returningCount := 0
		var returningList []ResolvedCommenter
		for k := range curSet {
			if _, ok := baseSet[k]; ok {
				returningCount++
				if rc, exists := unified.Commenters[k]; exists {
					returningList = append(returningList, *rc)
				}
			}
		}
		sort.Slice(returningList, func(i, j int) bool {
			return returningList[i].CommentCount > returningList[j].CommentCount
		})
		sum.ReturningCommenters = &returningCount
		if len(curSet) > 0 {
			rate := pct(returningCount, len(curSet))
			sum.ReturningRatePct = &rate
		} else {
			zero := 0.0
			sum.ReturningRatePct = &zero
		}
		sum.ReturningCommenterList = returningList
	}

	return sum
}

// ComputeAudienceOverlap computes pairwise Jaccard and shared/unique commenter lists across 2+ groups.
func ComputeAudienceOverlap(groups []CommentGroup) AudienceOverlapReport {
	rep := AudienceOverlapReport{
		MetricVersion: MetricVersion,
		GroupSizes:    make(map[string]int, len(groups)),
	}
	if len(groups) == 0 {
		return rep
	}

	// Resolve identities globally across all groups first so conflicting handles across groups are caught.
	totalComments := 0
	for _, g := range groups {
		totalComments += len(g.Comments)
	}
	allComments := make([]models.Comment, 0, totalComments)
	for _, g := range groups {
		allComments = append(allComments, g.Comments...)
	}
	globalRes := ResolveIdentities(allComments)
	rep.AmbiguousHandles = globalRes.AmbiguousHandles
	rep.UnresolvedRows = globalRes.UnresolvedComments

	groupSets := make([]map[string]struct{}, len(groups))
	for i, g := range groups {
		rep.GroupNames = append(rep.GroupNames, g.Name)
		set := make(map[string]struct{})
		for _, c := range g.Comments {
			uid := strings.TrimSpace(c.UserID)
			h := NormalizeHandle(c.Username)
			key := ""
			if c.ID != "" {
				key = globalRes.CommentToIdentity[c.ID]
			}
			if key == "" {
				// Handle comments with empty IDs deterministically
				if uid != "" {
					key = "id:" + uid
				} else if h != "" && h != "unknown" && h != "user_unknown" {
					amb := false
					for _, ah := range globalRes.AmbiguousHandles {
						if ah == h {
							amb = true
							break
						}
					}
					if !amb {
						key = "handle:" + h
					}
				}
			}
			if key != "" {
				set[key] = struct{}{}
			}
		}
		groupSets[i] = set
		rep.GroupSizes[g.Name] = len(set)
	}

	for i := 0; i < len(groups); i++ {
		for j := i + 1; j < len(groups); j++ {
			setA := groupSets[i]
			setB := groupSets[j]
			union := make(map[string]struct{}, len(setA)+len(setB))
			var sharedUsers, uniqueA, uniqueB []ResolvedCommenter

			for k := range setA {
				union[k] = struct{}{}
				rc := lookupCommenter(globalRes.Commenters, k)
				if _, inB := setB[k]; inB {
					sharedUsers = append(sharedUsers, rc)
				} else {
					uniqueA = append(uniqueA, rc)
				}
			}
			for k := range setB {
				union[k] = struct{}{}
				if _, inA := setA[k]; !inA {
					uniqueB = append(uniqueB, lookupCommenter(globalRes.Commenters, k))
				}
			}

			sortCommenters(sharedUsers)
			sortCommenters(uniqueA)
			sortCommenters(uniqueB)

			sharedCnt := len(sharedUsers)
			unionCnt := len(union)
			rep.Pairs = append(rep.Pairs, OverlapPair{
				GroupAID:         groups[i].ID,
				GroupAName:       groups[i].Name,
				GroupACommenters: len(setA),
				GroupBID:         groups[j].ID,
				GroupBName:       groups[j].Name,
				GroupBCommenters: len(setB),
				SharedCount:      sharedCnt,
				UnionCount:       unionCnt,
				JaccardPct:       pct(sharedCnt, unionCnt),
				PctOfGroupA:      pct(sharedCnt, len(setA)),
				PctOfGroupB:      pct(sharedCnt, len(setB)),
				SharedUsers:      sharedUsers,
				UniqueToA:        uniqueA,
				UniqueToB:        uniqueB,
			})
		}
	}

	if len(rep.AmbiguousHandles) > 0 {
		rep.CoverageNotes = append(rep.CoverageNotes,
			fmt.Sprintf("Excluded %d ambiguous handle(s) with conflicting user IDs from handle-only overlap matching.", len(rep.AmbiguousHandles)))
	}
	if rep.UnresolvedRows > 0 {
		rep.CoverageNotes = append(rep.CoverageNotes,
			fmt.Sprintf("%d row(s) lacked resolvable commenter identity and were excluded from overlap denominators.", rep.UnresolvedRows))
	}
	return rep
}

func lookupCommenter(m map[string]*ResolvedCommenter, key string) ResolvedCommenter {
	if rc, ok := m[key]; ok && rc != nil {
		return *rc
	}
	return ResolvedCommenter{IdentityKey: key}
}

func sortCommenters(list []ResolvedCommenter) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].CommentCount != list[j].CommentCount {
			return list[i].CommentCount > list[j].CommentCount
		}
		if list[i].TotalLikes != list[j].TotalLikes {
			return list[i].TotalLikes > list[j].TotalLikes
		}
		return list[i].IdentityKey < list[j].IdentityKey
	})
}

// DiscoverAdvocates identifies repeat positive/supportive commenters across eligible posts/comments.
func DiscoverAdvocates(comments []models.Comment, minPosts int, minComments int, brandHandle string) []AdvocateCandidate {
	return DiscoverAdvocatesWithOverrides(comments, minPosts, minComments, brandHandle, nil)
}

// EffectiveAdvocateThresholds reports the thresholds DiscoverAdvocatesWithOverrides actually applies.
func EffectiveAdvocateThresholds(minPosts int, minComments int) (int, int) {
	if minPosts < 1 {
		minPosts = 1
	}
	if minComments < 2 {
		minComments = 2
	}
	return minPosts, minComments
}

// DiscoverAdvocatesWithOverrides applies human supportive-label overrides before discovering advocates.
func DiscoverAdvocatesWithOverrides(comments []models.Comment, minPosts int, minComments int, brandHandle string, overrides map[string]LabelOverride) []AdvocateCandidate {
	minPosts, minComments = EffectiveAdvocateThresholds(minPosts, minComments)
	brand := NormalizeHandle(brandHandle)
	res := ResolveIdentities(comments)

	supportiveByKey := make(map[string]int)
	quotesByKey := make(map[string][]string)

	for _, c := range comments {
		if brand != "" && NormalizeHandle(c.Username) == brand {
			continue
		}
		key := res.CommentToIdentity[c.ID]
		if key == "" {
			continue
		}
		sOV, sOK := overrides[c.ID+"|supportive"]
		if suppEff, _ := applyLabelOverride(IsSupportivePraise(c.Text), sOV, sOK); suppEff {
			supportiveByKey[key]++
			if len(quotesByKey[key]) < 3 {
				quotesByKey[key] = append(quotesByKey[key], strings.TrimSpace(c.Text))
			}
		}
	}

	var out []AdvocateCandidate
	for key, rc := range res.Commenters {
		if brand != "" && rc.PrimaryHandle == brand {
			continue
		}
		distinctPosts := len(rc.Posts)
		if distinctPosts == 0 && rc.CommentCount > 0 {
			distinctPosts = 1
		}
		supp := supportiveByKey[key]
		if rc.CommentCount < minComments || distinctPosts < minPosts || supp == 0 {
			continue
		}
		out = append(out, AdvocateCandidate{
			ResolvedCommenter:  *rc,
			SupportiveComments: supp,
			DistinctPosts:      distinctPosts,
			EvidenceQuotes:     quotesByKey[key],
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].DistinctPosts != out[j].DistinctPosts {
			return out[i].DistinctPosts > out[j].DistinctPosts
		}
		if out[i].SupportiveComments != out[j].SupportiveComments {
			return out[i].SupportiveComments > out[j].SupportiveComments
		}
		if out[i].TotalLikes != out[j].TotalLikes {
			return out[i].TotalLikes > out[j].TotalLikes
		}
		return out[i].PrimaryHandle < out[j].PrimaryHandle
	})
	return out
}

// ComputeBaselineCreatorComparison compares groups on observed volume, substantive rate, intent, and peer overlap.
func ComputeBaselineCreatorComparison(groups []CommentGroup, brandHandle string) []CreatorBaselineRow {
	overlap := ComputeAudienceOverlap(groups)
	peerSums := map[string]float64{}
	peerCounts := map[string]int{}
	for _, p := range overlap.Pairs {
		peerSums[p.GroupAID] += p.JaccardPct
		peerCounts[p.GroupAID]++
		peerSums[p.GroupBID] += p.JaccardPct
		peerCounts[p.GroupBID]++
	}

	rows := make([]CreatorBaselineRow, 0, len(groups))
	for _, g := range groups {
		sum := ComputeAudienceSummary(g.Comments, nil, brandHandle)
		postSet := map[string]bool{}
		totalLikes := 0
		for _, c := range g.Comments {
			totalLikes += c.LikeCount
			if c.PostShortcode != "" {
				postSet[c.PostShortcode] = true
			}
		}
		avgLikes := 0.0
		if len(g.Comments) > 0 {
			avgLikes = round1(float64(totalLikes) / float64(len(g.Comments)))
		}
		var peerAvg *float64
		if cnt := peerCounts[g.ID]; cnt > 0 {
			v := round1(peerSums[g.ID] / float64(cnt))
			peerAvg = &v
		}
		rows = append(rows, CreatorBaselineRow{
			GroupID:                 g.ID,
			GroupName:               g.Name,
			Role:                    g.Role,
			PostCount:               len(postSet),
			ObservedComments:        sum.ObservedComments,
			IdentifiedCommenters:    sum.IdentifiedUniqueCommenters,
			IdentityCoveragePct:     sum.IdentityCoveragePct,
			SubstantiveComments:     sum.SubstantiveComments,
			SubstantiveRatePct:      sum.SubstantiveRatePct,
			QuestionComments:        sum.QuestionComments,
			QuestionRatePct:         sum.QuestionRatePct,
			HeuristicIntentComments: sum.HeuristicIntentComments,
			HeuristicIntentRatePct:  sum.HeuristicIntentRatePct,
			DistinctIntentUsers:     sum.DistinctIntentCommenters,
			RiskComments:            sum.RiskComments,
			VerifiedVoices:          sum.VerifiedComments,
			TotalLikes:              totalLikes,
			AvgLikes:                avgLikes,
			DuplicateSignalCount:    len(sum.DuplicateSignals),
			PeerOverlapJaccardAvg:   peerAvg,
		})
	}
	return rows
}

// ExportAudienceReport exports Audience summary, pairwise overlap, advocates, and creator comparison as XLSX or CSV.
func ExportAudienceReport(summary AudienceSummary, overlap AudienceOverlapReport, advocates []AdvocateCandidate, creators []CreatorBaselineRow, outputPath string, format string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return "", err
	}
	fmtLower := strings.ToLower(strings.TrimSpace(format))
	if fmtLower == "csv" || strings.HasSuffix(strings.ToLower(outputPath), ".csv") {
		if !strings.HasSuffix(strings.ToLower(outputPath), ".csv") {
			outputPath += ".csv"
		}
		f, err := os.Create(outputPath)
		if err != nil {
			return "", err
		}
		defer f.Close()
		w := csv.NewWriter(f)
		_ = w.Write([]string{"Section", "Name", "ObservedComments", "IdentifiedCommenters", "SubstantiveRatePct", "IntentRatePct", "SharedOrSupportive", "JaccardOrCoveragePct"})
		_ = w.Write([]string{"Summary", "Selected Dataset", strconv.Itoa(summary.ObservedComments), strconv.Itoa(summary.IdentifiedUniqueCommenters), fmt.Sprintf("%.1f", summary.SubstantiveRatePct), fmt.Sprintf("%.1f", summary.HeuristicIntentRatePct), "", fmt.Sprintf("%.1f", summary.IdentityCoveragePct)})
		for _, p := range overlap.Pairs {
			_ = w.Write([]string{"Overlap", p.GroupAName + " vs " + p.GroupBName, "", strconv.Itoa(p.UnionCount), "", "", strconv.Itoa(p.SharedCount), fmt.Sprintf("%.1f", p.JaccardPct)})
		}
		for _, a := range advocates {
			_ = w.Write([]string{"Advocate", "@" + a.PrimaryHandle, strconv.Itoa(a.CommentCount), strconv.Itoa(a.DistinctPosts), "", "", strconv.Itoa(a.SupportiveComments), ""})
		}
		for _, cr := range creators {
			_ = w.Write([]string{"Creator", cr.GroupName, strconv.Itoa(cr.ObservedComments), strconv.Itoa(cr.IdentifiedCommenters), fmt.Sprintf("%.1f", cr.SubstantiveRatePct), fmt.Sprintf("%.1f", cr.HeuristicIntentRatePct), strconv.Itoa(cr.HeuristicIntentComments), fmt.Sprintf("%.1f", cr.IdentityCoveragePct)})
		}
		w.Flush()
		return outputPath, w.Error()
	}

	if !strings.HasSuffix(strings.ToLower(outputPath), ".xlsx") {
		outputPath += ".xlsx"
	}
	wb := excelize.NewFile()
	defer wb.Close()

	// Sheet 1: Audience Summary
	const sSummary = "Audience Summary"
	_ = wb.SetSheetName(wb.GetSheetName(0), sSummary)
	_ = wb.SetCellValue(sSummary, "A1", "Metric")
	_ = wb.SetCellValue(sSummary, "B1", "Value")
	sumRows := [][2]any{
		{"metric_version", summary.MetricVersion},
		{"observed_comments", summary.ObservedComments},
		{"substantive_comments", summary.SubstantiveComments},
		{"substantive_rate_pct", summary.SubstantiveRatePct},
		{"identified_unique_commenters", summary.IdentifiedUniqueCommenters},
		{"identity_coverage_pct", summary.IdentityCoveragePct},
		{"unresolved_identity_comments", summary.UnresolvedIdentityComments},
		{"heuristic_intent_comments", summary.HeuristicIntentComments},
		{"heuristic_intent_rate_pct", summary.HeuristicIntentRatePct},
		{"distinct_intent_commenters", summary.DistinctIntentCommenters},
		{"question_comments", summary.QuestionComments},
		{"risk_comments", summary.RiskComments},
	}
	if summary.ReturningCommenters != nil {
		sumRows = append(sumRows, [2]any{"returning_commenters", *summary.ReturningCommenters})
	}
	if summary.ReturningRatePct != nil {
		sumRows = append(sumRows, [2]any{"returning_rate_pct", *summary.ReturningRatePct})
	}
	for i, r := range sumRows {
		_ = wb.SetCellValue(sSummary, fmt.Sprintf("A%d", i+2), r[0])
		_ = wb.SetCellValue(sSummary, fmt.Sprintf("B%d", i+2), r[1])
	}

	// Sheet 2: Overlap Matrix
	const sOverlap = "Audience Overlap"
	_, _ = wb.NewSheet(sOverlap)
	for c, h := range []string{"Group A", "Group B", "Group A Users", "Group B Users", "Shared", "Union", "Jaccard %", "% of Group A", "% of Group B"} {
		cell, _ := excelize.CoordinatesToCellName(c+1, 1)
		_ = wb.SetCellValue(sOverlap, cell, h)
	}
	for i, p := range overlap.Pairs {
		row := i + 2
		vals := []any{p.GroupAName, p.GroupBName, p.GroupACommenters, p.GroupBCommenters, p.SharedCount, p.UnionCount, p.JaccardPct, p.PctOfGroupA, p.PctOfGroupB}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, row)
			_ = wb.SetCellValue(sOverlap, cell, v)
		}
	}

	// Sheet 3: Advocates
	const sAdv = "Advocate Candidates"
	_, _ = wb.NewSheet(sAdv)
	for c, h := range []string{"Handle", "User ID", "Confidence", "Comments", "Supportive", "Distinct Posts", "Total Likes", "Sample Evidence"} {
		cell, _ := excelize.CoordinatesToCellName(c+1, 1)
		_ = wb.SetCellValue(sAdv, cell, h)
	}
	for i, a := range advocates {
		row := i + 2
		vals := []any{a.PrimaryHandle, a.UserID, a.Confidence, a.CommentCount, a.SupportiveComments, a.DistinctPosts, a.TotalLikes, strings.Join(a.EvidenceQuotes, " | ")}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, row)
			_ = wb.SetCellValue(sAdv, cell, v)
		}
	}

	// Sheet 4: Creator Baseline
	const sCreators = "Creator Comparison"
	_, _ = wb.NewSheet(sCreators)
	for c, h := range []string{"Group", "Posts", "Observed Comments", "Identified Users", "Substantive %", "Question %", "Intent %", "Distinct Intent Users", "Avg Likes", "Avg Peer Overlap %"} {
		cell, _ := excelize.CoordinatesToCellName(c+1, 1)
		_ = wb.SetCellValue(sCreators, cell, h)
	}
	for i, cr := range creators {
		row := i + 2
		var peerVal any = "N/A"
		if cr.PeerOverlapJaccardAvg != nil {
			peerVal = *cr.PeerOverlapJaccardAvg
		}
		vals := []any{cr.GroupName, cr.PostCount, cr.ObservedComments, cr.IdentifiedCommenters, cr.SubstantiveRatePct, cr.QuestionRatePct, cr.HeuristicIntentRatePct, cr.DistinctIntentUsers, cr.AvgLikes, peerVal}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, row)
			_ = wb.SetCellValue(sCreators, cell, v)
		}
	}

	if err := wb.SaveAs(outputPath); err != nil {
		return "", err
	}
	return outputPath, nil
}
