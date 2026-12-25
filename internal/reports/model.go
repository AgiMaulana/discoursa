package reports

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/campaigns"
	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/models"
	datascope "github.com/AgiMaulana/discoursa/internal/scope"
	"github.com/AgiMaulana/discoursa/internal/store"
)

const MaxLogoBytes = 5 * 1024 * 1024

// KPICard is a single headline metric rendered across Preview, PDF, PPTX, and XLSX.
type KPICard struct {
	Label   string `json:"label"`
	Value   string `json:"value"`
	Subtext string `json:"subtext,omitempty"`
}

// ChartItem is a single bar/value pair rendered in native PDF vector charts and PPTX slides.
type ChartItem struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit,omitempty"`
}

// ReportTable is a structured table shared identically across all output formats.
type ReportTable struct {
	Title   string     `json:"title"`
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
}

// ReportQuote is an evidence-linked audience comment quote (anonymized when policy requires).
type ReportQuote struct {
	CommentID string `json:"comment_id"`
	Author    string `json:"author"`
	Text      string `json:"text"`
	Likes     int    `json:"likes"`
	Shortcode string `json:"shortcode,omitempty"`
}

// ReportData is the canonical, immutable report snapshot that feeds UI preview, PDF, PPTX, XLSX, and CSV.
type ReportData struct {
	Scope               *datascope.Info    `json:"scope,omitempty"`
	ReportType          string             `json:"report_type"`
	Title               string             `json:"title"`
	Subtitle            string             `json:"subtitle,omitempty"`
	WorkspaceName       string             `json:"workspace_name"`
	GeneratedAt         string             `json:"generated_at"`
	MetricVersion       string             `json:"metric_version"`
	DatasetIDs          []string           `json:"dataset_ids,omitempty"`
	Sections            []string           `json:"sections"`
	Anonymized          bool               `json:"anonymized"`
	Brand               store.BrandProfile `json:"brand"`
	KPIs                []KPICard          `json:"kpis"`
	ExecutiveSummary    []string           `json:"executive_summary"`
	Notes               string             `json:"notes,omitempty"`
	ChartTitle          string             `json:"chart_title,omitempty"`
	ChartSeries         []ChartItem        `json:"chart_series,omitempty"`
	Tables              []ReportTable      `json:"tables,omitempty"`
	Quotes              []ReportQuote      `json:"quotes,omitempty"`
	CoverageMethodology []string           `json:"coverage_methodology"`
}

// ValidateLogoFile checks that a client logo exists, is <= 5MB, and is a valid PNG or JPEG image.
func ValidateLogoFile(path string) (mimeType string, data []byte, err error) {
	if strings.TrimSpace(path) == "" {
		return "", nil, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", nil, fmt.Errorf("logo file unavailable: %w", err)
	}
	if info.Size() > MaxLogoBytes {
		return "", nil, fmt.Errorf("logo exceeds 5MB limit (%d bytes)", info.Size())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", nil, err
	}
	if len(raw) >= 8 && bytes.Equal(raw[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return "image/png", raw, nil
	}
	if len(raw) >= 3 && raw[0] == 0xFF && raw[1] == 0xD8 && raw[2] == 0xFF {
		return "image/jpeg", raw, nil
	}
	return "", nil, errors.New("unsupported logo format (only PNG and JPEG are supported)")
}

// BuildInput holds inputs for building a reconciled ReportData payload.
type BuildInput struct {
	Scope            *datascope.Info
	ReportType       string
	Title            string
	Subtitle         string
	WorkspaceName    string
	DatasetIDs       []string
	Sections         []string
	Anonymize        bool
	Brand            store.BrandProfile
	ExecutiveSummary []string
	Notes            string
	Summary          analytics.AudienceSummary
	Overlap          analytics.AudienceOverlapReport
	Strategy         campaigns.CampaignStrategyReport
	Comments         []models.Comment
}

// BuildReportData constructs the unified ReportData contract, applying strict anonymization when requested.
func BuildReportData(in BuildInput) ReportData {
	if strings.TrimSpace(in.ReportType) == "" {
		in.ReportType = "campaign_recap"
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = in.Brand.ReportTitle
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = fmt.Sprintf("%s — Campaign Insights Report", in.WorkspaceName)
	}
	if len(in.Sections) == 0 {
		in.Sections = []string{"summary", "kpis", "chart", "creators", "quotes", "methodology"}
	}
	if in.Brand.PrimaryColor == "" {
		in.Brand.PrimaryColor = "#111111"
	}
	if in.Brand.SecondaryColor == "" {
		in.Brand.SecondaryColor = "#F5B700"
	}
	if in.Brand.AccentColor == "" {
		in.Brand.AccentColor = "#E11D48"
	}

	retVal := "N/A"
	retSub := "No baseline selected"
	if in.Summary.ReturningCommenters != nil {
		retVal = fmt.Sprintf("%d", *in.Summary.ReturningCommenters)
		if in.Summary.ReturningRatePct != nil {
			retSub = fmt.Sprintf("%.1f%% of identified", *in.Summary.ReturningRatePct)
		}
	}

	kpis := []KPICard{
		{
			Label:   "Observed Comments",
			Value:   fmt.Sprintf("%d", in.Summary.ObservedComments),
			Subtext: fmt.Sprintf("Substantive: %d (%.1f%%)", in.Summary.SubstantiveComments, in.Summary.SubstantiveRatePct),
		},
		{
			Label:   "Identified Commenters",
			Value:   fmt.Sprintf("%d", in.Summary.IdentifiedUniqueCommenters),
			Subtext: fmt.Sprintf("Identity coverage: %.1f%%", in.Summary.IdentityCoveragePct),
		},
		{
			Label:   "Buying Intent Signals",
			Value:   fmt.Sprintf("%d", in.Summary.HeuristicIntentComments),
			Subtext: fmt.Sprintf("%.1f%% (%d distinct users)", in.Summary.HeuristicIntentRatePct, in.Summary.DistinctIntentCommenters),
		},
		{
			Label:   "Returning Audience",
			Value:   retVal,
			Subtext: retSub,
		},
	}

	execSum := in.ExecutiveSummary
	if len(execSum) == 0 {
		execSum = []string{
			fmt.Sprintf("Collected %d observed comments (%d substantive, %.1f%% meaningful rate) across %d identified commenters.",
				in.Summary.ObservedComments, in.Summary.SubstantiveComments, in.Summary.SubstantiveRatePct, in.Summary.IdentifiedUniqueCommenters),
			fmt.Sprintf("Detected %d heuristic buying-intent comments (%.1f%%) from %d distinct commenters and %d questions (%.1f%%).",
				in.Summary.HeuristicIntentComments, in.Summary.HeuristicIntentRatePct, in.Summary.DistinctIntentCommenters, in.Summary.QuestionComments, in.Summary.QuestionRatePct),
		}
		if len(in.Strategy.Groups) > 0 {
			execSum = append(execSum, fmt.Sprintf("Evaluated %d creator/competitor group(s) with consistent denominators and traceable business metrics.", len(in.Strategy.Groups)))
		}
	}

	// Build chart series and tables from reconciled Strategy groups
	var chartSeries []ChartItem
	var tables []ReportTable
	if len(in.Strategy.Groups) > 0 {
		t := ReportTable{
			Title:   "Creator & Group Comparison",
			Headers: []string{"Group", "Role", "Comments", "Substantive %", "Intent %", "Spend", "Cost/Intent", "ROAS"},
		}
		for _, g := range in.Strategy.Groups {
			chartSeries = append(chartSeries, ChartItem{
				Label: g.GroupName,
				Value: float64(g.ObservedComments),
				Unit:  "comments",
			})
			cur := g.Cost.Currency
			fmtOpt := func(p *float64) string {
				if p == nil {
					return "N/A"
				}
				if cur != "" {
					return fmt.Sprintf("%s %.2f", cur, *p)
				}
				return fmt.Sprintf("%.2f", *p)
			}
			roasStr := "N/A"
			if g.Cost.ROAS != nil {
				roasStr = fmt.Sprintf("%.2fx", *g.Cost.ROAS)
			}
			t.Rows = append(t.Rows, []string{
				g.GroupName,
				g.Role,
				fmt.Sprintf("%d", g.ObservedComments),
				fmt.Sprintf("%.1f%%", g.SubstantiveRatePct),
				fmt.Sprintf("%.1f%%", g.HeuristicIntentRatePct),
				fmtOpt(g.Cost.AllocatedSpend),
				fmtOpt(g.Cost.CostPerIntentComment),
				roasStr,
			})
		}
		tables = append(tables, t)
	}
	if len(in.Overlap.Pairs) > 0 {
		ot := ReportTable{
			Title:   "Audience Overlap Matrix",
			Headers: []string{"Group A", "Group B", "Shared", "Union", "Jaccard %"},
		}
		for _, p := range in.Overlap.Pairs {
			ot.Rows = append(ot.Rows, []string{
				p.GroupAName, p.GroupBName,
				fmt.Sprintf("%d", p.SharedCount),
				fmt.Sprintf("%d", p.UnionCount),
				fmt.Sprintf("%.1f%%", p.JaccardPct),
			})
		}
		tables = append(tables, ot)
	}

	// Select top evidence-linked quotes and strictly anonymize when policy requires
	quoteComments := in.Comments
	var handleMap map[string]string
	if in.Anonymize {
		quoteComments, handleMap = exporter.AnonymizeCommentsForLLM(in.Comments)
	}
	var quotes []ReportQuote
	for _, c := range quoteComments {
		if len(quotes) >= 8 {
			break
		}
		if isNoise, _ := analytics.ClassifyNoise(c.Text); isNoise {
			continue
		}
		author := c.Username
		if author != "" && !strings.HasPrefix(author, "@") {
			author = "@" + author
		}
		quotes = append(quotes, ReportQuote{
			CommentID: c.ID,
			Author:    author,
			Text:      strings.TrimSpace(c.Text),
			Likes:     c.LikeCount,
			Shortcode: c.PostShortcode,
		})
	}

	// If anonymize is enabled, also scrub any raw handles from executive summary & notes
	if in.Anonymize && handleMap != nil {
		for i := range execSum {
			execSum[i] = exporter.RedactTextForLLM(execSum[i], handleMap)
		}
		in.Notes = exporter.RedactTextForLLM(in.Notes, handleMap)
	}

	var methodology []string
	if in.Scope != nil {
		methodology = append(methodology, "Scope: "+in.Scope.Summary)
		if in.Scope.CollectedFrom != "" || in.Scope.CollectedTo != "" {
			methodology = append(methodology, fmt.Sprintf("Collection Freshness: snapshots collected %s → %s; frozen snapshot data, not live Instagram feeds.", orDash(in.Scope.CollectedFrom), orDash(in.Scope.CollectedTo)))
		} else {
			methodology = append(methodology, "Collection Freshness: snapshot collected dates unavailable; frozen snapshot data, not live Instagram feeds.")
		}
	}
	methodology = append(methodology,
		fmt.Sprintf("Sample Size: %d observed comments · %d substantive (%.1f%%) · %d identified commenters · %d heuristic intent comments (%.1f%%) from %d distinct commenters · %d noise.",
			in.Summary.ObservedComments, in.Summary.SubstantiveComments, in.Summary.SubstantiveRatePct, in.Summary.IdentifiedUniqueCommenters, in.Summary.HeuristicIntentComments, in.Summary.HeuristicIntentRatePct, in.Summary.DistinctIntentCommenters, in.Summary.NoiseComments),
		fmt.Sprintf("Metric Contract: %s (Classifier %s) · Generated %s", analytics.MetricVersion, analytics.ClassifierVersion, time.Now().UTC().Format("2006-01-02 15:04 UTC")),
		fmt.Sprintf("Identity Coverage: %.1f%% (%d identified commenters, %d unresolved rows)", in.Summary.IdentityCoveragePct, in.Summary.IdentifiedUniqueCommenters, in.Summary.UnresolvedIdentityComments),
		"Observed Instagram metrics are separated from user-supplied business metrics; missing or zero-denominator values display N/A.",
	)
	if in.Anonymize {
		methodology = append(methodology, "Privacy Mode: Anonymized — commenter handles and mentions have been replaced with deterministic pseudonyms.")
	} else {
		methodology = append(methodology, "Privacy Mode: Not Anonymized — commenter handles may appear in quotes and exports.")
	}
	methodology = append(methodology, in.Summary.CoverageNotes...)
	methodology = append(methodology, in.Strategy.CoverageWarnings...)

	return ReportData{
		Scope:               in.Scope,
		ReportType:          in.ReportType,
		Title:               in.Title,
		Subtitle:            in.Subtitle,
		WorkspaceName:       in.WorkspaceName,
		GeneratedAt:         time.Now().UTC().Format(time.RFC3339),
		MetricVersion:       analytics.MetricVersion,
		DatasetIDs:          in.DatasetIDs,
		Sections:            in.Sections,
		Anonymized:          in.Anonymize,
		Brand:               in.Brand,
		KPIs:                kpis,
		ExecutiveSummary:    execSum,
		Notes:               in.Notes,
		ChartTitle:          "Observed Comments by Group",
		ChartSeries:         chartSeries,
		Tables:              tables,
		Quotes:              quotes,
		CoverageMethodology: methodology,
	}
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func sanitizeFileBase(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_-")
	if res == "" {
		return "report"
	}
	return res
}

// resolveNonCollidingPath guarantees an export never silently overwrites an existing report file.
func resolveNonCollidingPath(dir, baseName, ext string) string {
	cleanExt := "." + strings.TrimPrefix(strings.ToLower(ext), ".")
	candidate := filepath.Join(dir, baseName+cleanExt)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	for i := 2; i < 1000; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s_%d%s", baseName, i, cleanExt))
		if _, err := os.Stat(next); errors.Is(err, os.ErrNotExist) {
			return next
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%d%s", baseName, time.Now().UnixNano(), cleanExt))
}
