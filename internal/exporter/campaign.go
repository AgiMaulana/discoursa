package exporter

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/xuri/excelize/v2"

	"github.com/AgiMaulana/discoursa/internal/models"
)

var (
	campaignQuestionRe = regexp.MustCompile(`(?i)(\?|\b(how much|price|cost|where to buy|link|available|restock|in stock|shipping|deliver|size|sizing|berapa|harga|beli di mana|beli dimana|spill|kapan|ready|stock|stok|ongkir|cara beli|cara pesan)\b)`)
	campaignSpamRes    = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(dm|send)\s+(it\s+)?(on|to)\s+@`),
		regexp.MustCompile(`(?i)\bpromote\s+(it|this|your)\s+(on|with)\b`),
		regexp.MustCompile(`(?i)\bcheck\s+(my|our)\s+(bio|profile|page)\b`),
		regexp.MustCompile(`(?i)\bfree\s+(followers|likes|crypto|gift\s*card)\b`),
	}
)

// PostSummary holds per-post metrics for multi-post campaign comparison.
type PostSummary struct {
	Shortcode       string  `json:"shortcode"`
	PostURL         string  `json:"post_url"`
	Status          string  `json:"status"` // "ok", "partial", "error"
	Error           string  `json:"error,omitempty"`
	ScrapedCount    int     `json:"scraped_count"`
	ReplyCount      int     `json:"reply_count"`
	UniqueUsers     int     `json:"unique_users"`
	TotalLikes      int     `json:"total_likes"`
	AvgLikes        float64 `json:"avg_likes"`
	QuestionCount   int     `json:"question_count"`
	QuestionPct     float64 `json:"question_pct"`
	NoiseCount      int     `json:"noise_count"`
	NoisePct        float64 `json:"noise_pct"`
	TopCommentUser  string  `json:"top_comment_user,omitempty"`
	TopCommentLikes int     `json:"top_comment_likes,omitempty"`
	TopCommentText  string  `json:"top_comment_text,omitempty"`
}

// CampaignResult aggregates a multi-post batch scrape for reporting and comparison.
type CampaignResult struct {
	CampaignName     string           `json:"campaign_name"`
	CreatedAt        string           `json:"created_at"`
	Posts            []PostSummary    `json:"posts"`
	CombinedComments []models.Comment `json:"combined_comments"`
	Warnings         []string         `json:"warnings,omitempty"`
	ElapsedSeconds   float64          `json:"elapsed_seconds"`
}

func hasLetterOrDigit(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func isNoiseText(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return true
	}
	for _, re := range campaignSpamRes {
		if re.MatchString(t) {
			return true
		}
	}
	if !hasLetterOrDigit(t) {
		return true
	}
	noMentions := strings.TrimSpace(mentionPattern.ReplaceAllString(t, " "))
	return !hasLetterOrDigit(noMentions)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// ComputePostSummary calculates marketer comparison KPIs for a single ScrapeResult.
func ComputePostSummary(res *models.ScrapeResult) PostSummary {
	if res == nil {
		return PostSummary{Status: "error"}
	}
	meta := res.Metadata()
	status := "ok"
	if len(meta.Warnings) > 0 {
		status = "partial"
	}

	totalLikes := 0
	questions := 0
	noise := 0
	for _, c := range res.Comments {
		totalLikes += c.LikeCount
		if isNoiseText(c.Text) {
			noise++
		} else if campaignQuestionRe.MatchString(c.Text) {
			questions++
		}
	}

	avgLikes := 0.0
	questionPct := 0.0
	noisePct := 0.0
	if len(res.Comments) > 0 {
		n := float64(len(res.Comments))
		avgLikes = round1(float64(totalLikes) / n)
		questionPct = round1((float64(questions) / n) * 100)
		noisePct = round1((float64(noise) / n) * 100)
	}

	s := PostSummary{
		Shortcode:     meta.Shortcode,
		PostURL:       meta.PostURL,
		Status:        status,
		ScrapedCount:  meta.ScrapedCount,
		ReplyCount:    meta.ReplyCount,
		UniqueUsers:   meta.UniqueUsers,
		TotalLikes:    totalLikes,
		AvgLikes:      avgLikes,
		QuestionCount: questions,
		QuestionPct:   questionPct,
		NoiseCount:    noise,
		NoisePct:      noisePct,
	}
	if top := res.TopComment(); top != nil {
		s.TopCommentUser = top.Username
		s.TopCommentLikes = top.LikeCount
		s.TopCommentText = top.Text
	}
	return s
}

// ExportCampaign writes a multi-post campaign to one or more formats.
func ExportCampaign(res *CampaignResult, outputPath string, formats []models.ExportFormat, opts ExportOptions) ([]string, error) {
	if res == nil {
		return nil, fmt.Errorf("campaign result is nil")
	}
	if len(formats) == 0 {
		formats = []models.ExportFormat{InferFormat(outputPath)}
	}

	effective := *res
	if opts.Anonymize {
		effective.CombinedComments = AnonymizeComments(res.CombinedComments)
	}

	written := make([]string, 0, len(formats))
	for _, fmtType := range formats {
		target := outputPath
		if len(formats) > 1 || strings.ToLower(filepath.Ext(outputPath)) != "."+string(fmtType) {
			target = withSuffix(outputPath, string(fmtType))
		}
		var err error
		switch fmtType {
		case models.FormatXLSX:
			err = ExportCampaignWorkbook(&effective, target, opts)
		case models.FormatCSV:
			err = ExportCSVWithOptions(effective.CombinedComments, target, opts)
		case models.FormatJSON:
			err = exportCampaignJSON(&effective, target)
		case models.FormatJSONL:
			err = ExportJSONL(effective.CombinedComments, target)
		default:
			err = fmt.Errorf("unsupported export format %q", fmtType)
		}
		if err != nil {
			return written, err
		}
		written = append(written, target)
	}
	return written, nil
}

func exportCampaignJSON(res *CampaignResult, outputPath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outputPath, append(data, '\n'), 0o644)
}

// ExportCampaignWorkbook writes a 3-sheet Excel workbook: Campaign Comparison, All Comments, Summary.
func ExportCampaignWorkbook(res *CampaignResult, outputPath string, opts ExportOptions) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	wb := excelize.NewFile()
	defer wb.Close()

	const compSheet = "Campaign Comparison"
	const commentsSheet = "All Comments"
	const summarySheet = "Summary"

	defaultSheet := wb.GetSheetName(0)
	if err := wb.SetSheetName(defaultSheet, compSheet); err != nil {
		return err
	}

	headerStyle, err := wb.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#1F2937"}, Pattern: 1},
		Font:      &excelize.Font{Family: "Calibri", Size: 11, Bold: true, Color: "#FFFFFF"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	if err != nil {
		return err
	}
	wrapStyle, err := wb.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Vertical: "top", WrapText: true},
	})
	if err != nil {
		return err
	}
	topStyle, err := wb.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Vertical: "top"},
	})
	if err != nil {
		return err
	}

	// Sheet 1: Campaign Comparison
	compHeaders := []string{
		"Shortcode", "Post URL", "Status", "Comments", "Replies", "Unique Users",
		"Total Likes", "Avg Likes", "Questions", "Question %", "Noise", "Noise %",
		"Top Comment User", "Top Comment Likes", "Top Comment Text", "Error",
	}
	for i, h := range compHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = wb.SetCellValue(compSheet, cell, h)
		_ = wb.SetCellStyle(compSheet, cell, cell, headerStyle)
	}
	for idx, p := range res.Posts {
		r := idx + 2
		topUser := p.TopCommentUser
		if opts.Anonymize && topUser != "" {
			topUser = "anonymized"
		}
		vals := []any{
			sanitizeExcelString(p.Shortcode),
			sanitizeExcelString(p.PostURL),
			sanitizeExcelString(p.Status),
			p.ScrapedCount,
			p.ReplyCount,
			p.UniqueUsers,
			p.TotalLikes,
			p.AvgLikes,
			p.QuestionCount,
			p.QuestionPct,
			p.NoiseCount,
			p.NoisePct,
			sanitizeExcelString(topUser),
			p.TopCommentLikes,
			sanitizeExcelString(p.TopCommentText),
			sanitizeExcelString(p.Error),
		}
		for cIdx, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, r)
			_ = wb.SetCellValue(compSheet, cell, v)
			if cIdx == 14 {
				_ = wb.SetCellStyle(compSheet, cell, cell, wrapStyle)
			} else {
				_ = wb.SetCellStyle(compSheet, cell, cell, topStyle)
			}
		}
	}
	_ = wb.SetPanes(compSheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	_ = wb.SetColWidth(compSheet, "A", "A", 16)
	_ = wb.SetColWidth(compSheet, "B", "B", 38)
	_ = wb.SetColWidth(compSheet, "C", "L", 13)
	_ = wb.SetColWidth(compSheet, "M", "N", 18)
	_ = wb.SetColWidth(compSheet, "O", "O", 48)
	_ = wb.SetColWidth(compSheet, "P", "P", 32)

	// Sheet 2: All Comments
	if _, err := wb.NewSheet(commentsSheet); err != nil {
		return err
	}
	for colIdx, colName := range ExportColumns {
		cell, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
		_ = wb.SetCellValue(commentsSheet, cell, colName)
		_ = wb.SetCellStyle(commentsSheet, cell, cell, headerStyle)
	}
	for i, c := range res.CombinedComments {
		rowNum := i + 2
		vals := []any{
			sanitizeExcelString(c.ID),
			sanitizeExcelString(c.ParentID),
			c.IsReply,
			sanitizeExcelString(c.Username),
			sanitizeExcelString(c.FullName),
			sanitizeExcelString(c.UserID),
			c.IsVerified,
			sanitizeExcelString(c.Text),
			sanitizeExcelString(c.CreatedAt),
			c.LikeCount,
			c.ReplyCount,
			sanitizeExcelString(c.PostShortcode),
			sanitizeExcelString(c.PostURL),
		}
		for colIdx, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowNum)
			_ = wb.SetCellValue(commentsSheet, cell, v)
			if ExportColumns[colIdx] == "text" {
				_ = wb.SetCellStyle(commentsSheet, cell, cell, wrapStyle)
			} else {
				_ = wb.SetCellStyle(commentsSheet, cell, cell, topStyle)
			}
		}
	}
	_ = wb.SetPanes(commentsSheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	lastCol, _ := excelize.ColumnNumberToName(len(ExportColumns))
	lastRow := len(res.CombinedComments) + 1
	if lastRow < 1 {
		lastRow = 1
	}
	_ = wb.AutoFilter(commentsSheet, fmt.Sprintf("A1:%s%d", lastCol, lastRow), nil)
	_ = wb.SetColWidth(commentsSheet, "H", "H", 58)
	_ = wb.SetColWidth(commentsSheet, "L", "M", 26)

	// Sheet 3: Summary
	if _, err := wb.NewSheet(summarySheet); err != nil {
		return err
	}
	_ = wb.SetCellValue(summarySheet, "A1", "Metric")
	_ = wb.SetCellValue(summarySheet, "B1", "Value")
	_ = wb.SetCellStyle(summarySheet, "A1", "B1", headerStyle)

	uniqueAcross := make(map[string]struct{})
	totalReplies := 0
	for _, c := range res.CombinedComments {
		if c.IsReply {
			totalReplies++
		}
		if c.Username != "" {
			uniqueAcross[strings.ToLower(c.Username)] = struct{}{}
		}
	}
	name := res.CampaignName
	if strings.TrimSpace(name) == "" {
		name = "Multi-Post Campaign"
	}
	summaryRows := [][2]any{
		{"campaign_name", sanitizeExcelString(name)},
		{"created_at", sanitizeExcelString(res.CreatedAt)},
		{"posts_count", len(res.Posts)},
		{"total_comments", len(res.CombinedComments)},
		{"total_replies", totalReplies},
		{"unique_users_across_campaign", len(uniqueAcross)},
		{"elapsed_seconds", round1(res.ElapsedSeconds)},
		{"anonymized", opts.Anonymize},
	}
	if len(res.Warnings) > 0 {
		summaryRows = append(summaryRows, [2]any{"warnings", sanitizeExcelString(strings.Join(res.Warnings, "; "))})
	}
	for i, row := range summaryRows {
		r := i + 2
		_ = wb.SetCellValue(summarySheet, fmt.Sprintf("A%d", r), row[0])
		_ = wb.SetCellValue(summarySheet, fmt.Sprintf("B%d", r), row[1])
	}
	_ = wb.SetColWidth(summarySheet, "A", "A", 30)
	_ = wb.SetColWidth(summarySheet, "B", "B", 60)

	return wb.SaveAs(outputPath)
}
