package insights

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/models"
)

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func pct(part, total int) float64 {
	if total <= 0 {
		return 0
	}
	return round1((float64(part) / float64(total)) * 100)
}

// Aggregate deterministically computes unweighted and like-weighted (1 + like_count) statistics.
func Aggregate(ds PreparedDataset, annotations map[string]Annotation, sourceMeta map[string]any) SummaryStats {
	polCount := map[string]int{"positive": 0, "negative": 0, "neutral": 0, "mixed": 0}
	polWeight := map[string]int{"positive": 0, "negative": 0, "neutral": 0, "mixed": 0}
	emoCount := map[string]int{}
	emoWeight := map[string]int{}

	type aspectAcc struct {
		count     int
		weight    int
		polCounts map[string]int
		emoCounts map[string]int
		drivers   []string
		quotes    []QuoteRef
	}
	aspects := map[string]*aspectAcc{}

	var (
		analyzed    int
		totalWeight int
		unanswered  []QuoteRef
		verified    []QuoteRef
		riskFlags   []QuoteRef
		warnings    []string
	)

	for _, pc := range ds.Target {
		ann, ok := annotations[pc.Comment.ID]
		if !ok {
			continue
		}
		ann.Normalize()
		analyzed++
		w := 1 + pc.Comment.LikeCount
		if w < 1 {
			w = 1
		}
		totalWeight += w

		polCount[ann.Polarity]++
		polWeight[ann.Polarity] += w
		emoCount[ann.Emotion]++
		emoWeight[ann.Emotion] += w

		qref := QuoteRef{
			ID:         pc.Comment.ID,
			Username:   pc.Comment.Username,
			IsVerified: pc.Comment.IsVerified,
			LikeCount:  pc.Comment.LikeCount,
			Text:       pc.Comment.Text,
			Polarity:   ann.Polarity,
			Emotion:    ann.Emotion,
			Driver:     ann.Driver,
		}

		for _, asp := range ann.Aspects {
			acc, exists := aspects[asp]
			if !exists {
				acc = &aspectAcc{
					polCounts: map[string]int{},
					emoCounts: map[string]int{},
				}
				aspects[asp] = acc
			}
			acc.count++
			acc.weight += w
			acc.polCounts[ann.Polarity]++
			acc.emoCounts[ann.Emotion]++
			if ann.Driver != "" {
				acc.drivers = append(acc.drivers, ann.Driver)
			}
			acc.quotes = append(acc.quotes, qref)
		}

		if (ann.IsQuestion || ann.Emotion == "curious_purchase_intent" || ann.Emotion == "confused") && !pc.IsBrand && !pc.HasBrandReply {
			unanswered = append(unanswered, qref)
		}
		if pc.Comment.IsVerified {
			verified = append(verified, qref)
		}
		if ann.IsRiskFlag {
			riskFlags = append(riskFlags, qref)
		}
	}

	if analyzed < len(ds.Target) {
		warnings = append(warnings, fmt.Sprintf("%d of %d target comments were missing annotations", len(ds.Target)-analyzed, len(ds.Target)))
	}

	polOrder := []string{"positive", "negative", "neutral", "mixed"}
	polStats := make([]PolarityStat, 0, len(polOrder))
	for _, p := range polOrder {
		polStats = append(polStats, PolarityStat{
			Polarity:      p,
			Count:         polCount[p],
			VolumePct:     pct(polCount[p], analyzed),
			WeightedScore: polWeight[p],
			WeightedPct:   pct(polWeight[p], totalWeight),
		})
	}

	emoStats := make([]EmotionStat, 0, len(emoCount))
	for emo, cnt := range emoCount {
		emoStats = append(emoStats, EmotionStat{
			Emotion:       emo,
			Count:         cnt,
			VolumePct:     pct(cnt, analyzed),
			WeightedScore: emoWeight[emo],
			WeightedPct:   pct(emoWeight[emo], totalWeight),
		})
	}
	sort.Slice(emoStats, func(i, j int) bool {
		if emoStats[i].Count != emoStats[j].Count {
			return emoStats[i].Count > emoStats[j].Count
		}
		return emoStats[i].WeightedScore > emoStats[j].WeightedScore
	})

	aspectStats := make([]AspectStat, 0, len(aspects))
	for name, acc := range aspects {
		sort.SliceStable(acc.quotes, func(i, j int) bool {
			return acc.quotes[i].LikeCount > acc.quotes[j].LikeCount
		})
		reps := acc.quotes
		if len(reps) > 4 {
			reps = reps[:4]
		}
		// Deduplicate top drivers
		driverSeen := map[string]bool{}
		topDrivers := make([]string, 0, 5)
		for _, d := range acc.drivers {
			k := strings.ToLower(d)
			if !driverSeen[k] {
				driverSeen[k] = true
				topDrivers = append(topDrivers, d)
				if len(topDrivers) >= 5 {
					break
				}
			}
		}
		aspectStats = append(aspectStats, AspectStat{
			Aspect:            name,
			Count:             acc.count,
			VolumePct:         pct(acc.count, analyzed),
			WeightedScore:     acc.weight,
			WeightedPct:       pct(acc.weight, totalWeight),
			PolarityCounts:    acc.polCounts,
			TopEmotions:       acc.emoCounts,
			TopDrivers:        topDrivers,
			RepresentativeRef: reps,
		})
	}
	sort.Slice(aspectStats, func(i, j int) bool {
		if aspectStats[i].Count != aspectStats[j].Count {
			return aspectStats[i].Count > aspectStats[j].Count
		}
		return aspectStats[i].WeightedScore > aspectStats[j].WeightedScore
	})

	sortQuotes := func(list []QuoteRef, max int) []QuoteRef {
		sort.SliceStable(list, func(i, j int) bool { return list[i].LikeCount > list[j].LikeCount })
		if len(list) > max {
			return list[:max]
		}
		return list
	}

	return SummaryStats{
		SourceMetadata: sourceMeta,
		Dataset: DatasetStats{
			TotalComments:       len(ds.All),
			SubstantiveCount:    len(ds.Substantive),
			NoiseCount:          ds.NoiseCount,
			NoiseBreakdown:      ds.NoiseByReason,
			Sampled:             ds.Sampled,
			AnalysisTargetCount: len(ds.Target),
			AnalyzedCount:       analyzed,
			TotalLikeWeight:     totalWeight,
			CoveragePct:         pct(analyzed, len(ds.Target)),
		},
		ValidationWarnings:  warnings,
		PolarityBreakdown:   polStats,
		EmotionBreakdown:    emoStats,
		AspectBreakdown:     aspectStats,
		UnansweredQuestions: sortQuotes(unanswered, 15),
		VerifiedVoices:      sortQuotes(verified, 15),
		RiskFlags:           sortQuotes(riskFlags, 20),
	}
}

// RenderMarkdownReport builds a marketing-ready Markdown report from a ReportBundle.
func RenderMarkdownReport(bundle *ReportBundle) string {
	var b strings.Builder
	s := bundle.Summary
	b.WriteString("# Instagram Comment Insights Report\n\n")
	if bundle.Provider != "" {
		fmt.Fprintf(&b, "- **Engine:** `%s` (`%s`)\n", bundle.Provider, bundle.Model)
	}
	fmt.Fprintf(&b, "- **Dataset:** %d total comments (%d substantive analyzed, %d noise filtered, total like-weight %d)\n\n",
		s.Dataset.TotalComments, s.Dataset.AnalyzedCount, s.Dataset.NoiseCount, s.Dataset.TotalLikeWeight)
	b.WriteString("> Limitations: sentiment describes the analyzed sample (not the entire audience). Comment likes signal agreement, not independent people. Generated copy is an unpublished draft requiring human verification.\n\n")

	if len(bundle.Synthesis.ExecutiveSummary) > 0 {
		b.WriteString("## Executive Summary\n\n")
		for _, bullet := range bundle.Synthesis.ExecutiveSummary {
			fmt.Fprintf(&b, "- %s\n", bullet)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Macro Sentiment Breakdown\n\n")
	b.WriteString("| Polarity | Volume | Volume % | Like-Weighted Score | Like-Weighted % |\n")
	b.WriteString("| --- | ---: | ---: | ---: | ---: |\n")
	for _, p := range s.PolarityBreakdown {
		fmt.Fprintf(&b, "| %s | %d | %.1f%% | %d | %.1f%% |\n", p.Polarity, p.Count, p.VolumePct, p.WeightedScore, p.WeightedPct)
	}
	b.WriteString("\n## Granular Emotion Breakdown\n\n")
	b.WriteString("| Emotion | Volume | Volume % | Like-Weighted % |\n")
	b.WriteString("| --- | ---: | ---: | ---: |\n")
	for _, e := range s.EmotionBreakdown {
		fmt.Fprintf(&b, "| %s | %d | %.1f%% | %.1f%% |\n", e.Emotion, e.Count, e.VolumePct, e.WeightedPct)
	}

	if len(s.AspectBreakdown) > 0 {
		b.WriteString("\n## Aspect-Based Driver Analysis\n\n")
		for _, a := range s.AspectBreakdown {
			fmt.Fprintf(&b, "### %s (%d mentions, %.1f%% like-weighted)\n", a.Aspect, a.Count, a.WeightedPct)
			if len(a.TopDrivers) > 0 {
				fmt.Fprintf(&b, "- **Key drivers:** %s\n", strings.Join(a.TopDrivers, "; "))
			}
			for _, q := range a.RepresentativeRef {
				fmt.Fprintf(&b, "- `@%s` (%d likes, %s): \"%s\"\n", q.Username, q.LikeCount, q.Emotion, strings.ReplaceAll(q.Text, "\n", " "))
			}
			b.WriteString("\n")
		}
	}

	if bundle.Synthesis.PinnedFAQ != "" {
		b.WriteString("## Draft Pinned Comment / FAQ (NOT PUBLISHED - requires human verification)\n\n")
		b.WriteString(bundle.Synthesis.PinnedFAQ + "\n\n")
		b.WriteString("> " + DraftCopyDisclaimer + "\n\n")
	}
	if len(bundle.Synthesis.EvidenceToVerify) > 0 {
		b.WriteString("### Evidence to Verify Draft Claims Against\n\n")
		for _, q := range bundle.Synthesis.EvidenceToVerify {
			fmt.Fprintf(&b, "- `@%s` (%d likes): \"%s\"\n", q.Username, q.LikeCount, strings.ReplaceAll(q.Text, "\n", " "))
		}
		b.WriteString("\n")
	}

	if len(s.RiskFlags) > 0 {
		b.WriteString("## PR / Risk Flags\n\n")
		for _, r := range s.RiskFlags {
			fmt.Fprintf(&b, "- `@%s` (%d likes): \"%s\" — *%s*\n", r.Username, r.LikeCount, strings.ReplaceAll(r.Text, "\n", " "), r.Driver)
		}
		b.WriteString("\n")
	}

	return b.String()
}

// ImportReportFromSummaryFile loads an existing summary_stats.json (and sibling enriched_comments.jsonl / insights_report.md).
func ImportReportFromSummaryFile(summaryPath string) (*ReportBundle, error) {
	raw, err := os.ReadFile(summaryPath)
	if err != nil {
		return nil, err
	}
	var stats SummaryStats
	if err := json.Unmarshal(raw, &stats); err != nil {
		return nil, fmt.Errorf("parse summary_stats.json: %w", err)
	}

	bundle := &ReportBundle{
		Summary:     stats,
		Annotations: map[string]Annotation{},
		Provider:    "imported",
		Model:       "ig-comment-insights",
		SourceFile:  summaryPath,
	}

	dir := filepath.Dir(summaryPath)
	// Load optional sibling enriched_comments.jsonl
	if f, err := os.Open(filepath.Join(dir, "enriched_comments.jsonl")); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			var row struct {
				ID               string   `json:"id"`
				Polarity         string   `json:"polarity"`
				Emotion          string   `json:"emotion"`
				SecondaryEmotion string   `json:"secondary_emotion"`
				Aspects          []string `json:"aspects"`
				Driver           string   `json:"driver"`
				IsQuestion       bool     `json:"is_question"`
				IsRiskFlag       bool     `json:"is_risk_flag"`
				Confidence       float64  `json:"confidence"`
			}
			if json.Unmarshal(sc.Bytes(), &row) == nil && row.ID != "" && row.Polarity != "" {
				ann := Annotation{
					ID:               row.ID,
					Polarity:         row.Polarity,
					Emotion:          row.Emotion,
					SecondaryEmotion: row.SecondaryEmotion,
					Aspects:          row.Aspects,
					Driver:           row.Driver,
					IsQuestion:       row.IsQuestion,
					IsRiskFlag:       row.IsRiskFlag,
					Confidence:       row.Confidence,
				}
				ann.Normalize()
				bundle.Annotations[row.ID] = ann
			}
		}
	}

	if md, err := os.ReadFile(filepath.Join(dir, "insights_report.md")); err == nil {
		bundle.MarkdownReport = string(md)
	} else {
		bundle.MarkdownReport = RenderMarkdownReport(bundle)
	}
	return bundle, nil
}

// ExportBundle writes summary_stats.json, insights_report.md, and enriched_comments.xlsx into outDir.
func ExportBundle(bundle *ReportBundle, comments []models.Comment, outDir string) ([]string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	var written []string

	// 1. summary_stats.json
	statsPath := filepath.Join(outDir, "summary_stats.json")
	statsBytes, err := json.MarshalIndent(bundle.Summary, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(statsPath, append(statsBytes, '\n'), 0o644); err != nil {
		return nil, err
	}
	written = append(written, statsPath)

	// 2. insights_report.md
	mdPath := filepath.Join(outDir, "insights_report.md")
	md := bundle.MarkdownReport
	if strings.TrimSpace(md) == "" {
		md = RenderMarkdownReport(bundle)
	}
	if err := os.WriteFile(mdPath, []byte(md), 0o644); err != nil {
		return nil, err
	}
	written = append(written, mdPath)

	// 3. enriched_comments.xlsx
	if len(comments) > 0 {
		xlsxPath := filepath.Join(outDir, "enriched_comments.xlsx")
		if err := exportEnrichedExcel(bundle, comments, xlsxPath); err != nil {
			return written, err
		}
		written = append(written, xlsxPath)
	}
	return written, nil
}

func exportEnrichedExcel(bundle *ReportBundle, comments []models.Comment, outPath string) error {
	wb := excelize.NewFile()
	defer wb.Close()

	const sheet = "Enriched Comments"
	const summarySheet = "Sentiment Summary"
	_ = wb.SetSheetName(wb.GetSheetName(0), sheet)

	headerStyle, _ := wb.NewStyle(&excelize.Style{
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#1F2937"}, Pattern: 1},
		Font: &excelize.Font{Family: "Calibri", Size: 11, Bold: true, Color: "#FFFFFF"},
	})

	cols := append(append([]string{}, exporter.ExportColumns...),
		"polarity", "emotion", "secondary_emotion", "aspects", "driver", "is_question", "is_risk_flag", "confidence")

	for i, col := range cols {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = wb.SetCellValue(sheet, cell, col)
		_ = wb.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	for idx, c := range comments {
		r := idx + 2
		ann := bundle.Annotations[c.ID]
		vals := []any{
			c.ID, c.ParentID, c.IsReply, c.Username, c.FullName, c.UserID, c.IsVerified,
			c.Text, c.CreatedAt, c.LikeCount, c.ReplyCount, c.PostShortcode, c.PostURL,
			ann.Polarity, ann.Emotion, ann.SecondaryEmotion, strings.Join(ann.Aspects, "; "),
			ann.Driver, ann.IsQuestion, ann.IsRiskFlag, ann.Confidence,
		}
		for ci, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(ci+1, r)
			_ = wb.SetCellValue(sheet, cell, v)
		}
	}
	_ = wb.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	_ = wb.SetColWidth(sheet, "H", "H", 54)
	_ = wb.SetColWidth(sheet, "Q", "R", 36)

	_, _ = wb.NewSheet(summarySheet)
	_ = wb.SetCellValue(summarySheet, "A1", "Polarity")
	_ = wb.SetCellValue(summarySheet, "B1", "Count")
	_ = wb.SetCellValue(summarySheet, "C1", "Volume %")
	_ = wb.SetCellValue(summarySheet, "D1", "Like-Weighted Score")
	_ = wb.SetCellValue(summarySheet, "E1", "Like-Weighted %")
	_ = wb.SetCellStyle(summarySheet, "A1", "E1", headerStyle)
	for i, p := range bundle.Summary.PolarityBreakdown {
		r := i + 2
		_ = wb.SetCellValue(summarySheet, fmt.Sprintf("A%d", r), p.Polarity)
		_ = wb.SetCellValue(summarySheet, fmt.Sprintf("B%d", r), p.Count)
		_ = wb.SetCellValue(summarySheet, fmt.Sprintf("C%d", r), p.VolumePct)
		_ = wb.SetCellValue(summarySheet, fmt.Sprintf("D%d", r), p.WeightedScore)
		_ = wb.SetCellValue(summarySheet, fmt.Sprintf("E%d", r), p.WeightedPct)
	}
	_ = wb.SetColWidth(summarySheet, "A", "E", 20)
	return wb.SaveAs(outPath)
}
