package exporter

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/AgiMaulana/discoursa/internal/models"
)

// ExportColumns defines the ordered columns written to Excel and CSV files.
var ExportColumns = []string{
	"id",
	"parent_id",
	"is_reply",
	"username",
	"full_name",
	"user_id",
	"is_verified",
	"text",
	"created_at",
	"like_count",
	"reply_count",
	"post_shortcode",
	"post_url",
}

// SupportedFormats lists all supported export formats.
var SupportedFormats = []models.ExportFormat{
	models.FormatXLSX,
	models.FormatCSV,
	models.FormatJSON,
	models.FormatJSONL,
}

var illegalXMLRe = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f]`)

func sanitizeExcelString(s string) string {
	return illegalXMLRe.ReplaceAllString(s, "")
}

// ParseFormats parses a comma-separated format list (e.g. "xlsx,csv,json").
func ParseFormats(raw string) ([]models.ExportFormat, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var out []models.ExportFormat
	seen := make(map[models.ExportFormat]struct{})
	for _, part := range strings.Split(raw, ",") {
		f := models.ExportFormat(strings.ToLower(strings.TrimSpace(part)))
		if f == "" {
			continue
		}
		if !IsSupportedFormat(f) {
			return nil, fmt.Errorf("invalid format %q (supported: xlsx, csv, json, jsonl)", f)
		}
		if _, ok := seen[f]; !ok {
			seen[f] = struct{}{}
			out = append(out, f)
		}
	}
	return out, nil
}

// IsSupportedFormat checks whether f is one of xlsx, csv, json, jsonl.
func IsSupportedFormat(f models.ExportFormat) bool {
	for _, s := range SupportedFormats {
		if s == f {
			return true
		}
	}
	return false
}

// InferFormat infers the export format from a file path extension, defaulting to xlsx.
func InferFormat(path string) models.ExportFormat {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	f := models.ExportFormat(ext)
	if IsSupportedFormat(f) {
		return f
	}
	return models.FormatXLSX
}

func withSuffix(basePath string, ext string) string {
	cur := filepath.Ext(basePath)
	if cur == "" {
		return basePath + "." + ext
	}
	return strings.TrimSuffix(basePath, cur) + "." + ext
}

// TriageExportInfo holds optional community triage metadata attached to a comment ID.
type TriageExportInfo struct {
	Tag  string `json:"tag"`
	Note string `json:"note"`
}

// ExportOptions customizes export output for curated views, anonymization, and handoffs.
type ExportOptions struct {
	Anonymize   bool                        `json:"anonymize"`
	FilterLabel string                      `json:"filter_label"`
	TriageTags  map[string]TriageExportInfo `json:"triage_tags,omitempty"`
}

// ExportResult writes a ScrapeResult to one or more formats and returns the written paths.
func ExportResult(result *models.ScrapeResult, outputPath string, formats []models.ExportFormat) ([]string, error) {
	return ExportResultWithOptions(result, outputPath, formats, ExportOptions{})
}

// ExportResultWithOptions writes a ScrapeResult using ExportOptions (e.g. anonymization, triage columns).
func ExportResultWithOptions(result *models.ScrapeResult, outputPath string, formats []models.ExportFormat, opts ExportOptions) ([]string, error) {
	if result == nil {
		return nil, fmt.Errorf("scrape result is nil")
	}
	if len(formats) == 0 {
		formats = []models.ExportFormat{InferFormat(outputPath)}
	}

	effective := *result
	if opts.Anonymize {
		effective.Comments = AnonymizeComments(result.Comments)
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
			err = ExportExcelWithOptions(&effective, target, opts)
		case models.FormatCSV:
			err = ExportCSVWithOptions(effective.Comments, target, opts)
		case models.FormatJSON:
			err = ExportJSON(&effective, target)
		case models.FormatJSONL:
			err = ExportJSONL(effective.Comments, target)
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

// ExportCSV exports comments to UTF-8 CSV with BOM for seamless Excel compatibility.
func ExportCSV(comments []models.Comment, outputPath string) error {
	return ExportCSVWithOptions(comments, outputPath, ExportOptions{})
}

// ExportCSVWithOptions exports comments to UTF-8 CSV with BOM, optionally including triage columns.
func ExportCSVWithOptions(comments []models.Comment, outputPath string, opts ExportOptions) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer f.Close()

	// Write UTF-8 BOM
	if _, err := f.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}

	includeTriage := len(opts.TriageTags) > 0
	cols := make([]string, len(ExportColumns))
	copy(cols, ExportColumns)
	if includeTriage {
		cols = append(cols, "triage_tag", "triage_note")
	}

	w := csv.NewWriter(f)
	if err := w.Write(cols); err != nil {
		return err
	}
	for _, c := range comments {
		row := []string{
			c.ID,
			c.ParentID,
			strconv.FormatBool(c.IsReply),
			c.Username,
			c.FullName,
			c.UserID,
			strconv.FormatBool(c.IsVerified),
			c.Text,
			c.CreatedAt,
			strconv.Itoa(c.LikeCount),
			strconv.Itoa(c.ReplyCount),
			c.PostShortcode,
			c.PostURL,
		}
		if includeTriage {
			info := opts.TriageTags[c.ID]
			row = append(row, info.Tag, info.Note)
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// ExportJSON exports scrape metadata and comments to formatted JSON.
func ExportJSON(result *models.ScrapeResult, outputPath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	payload := struct {
		Metadata models.Metadata  `json:"metadata"`
		Comments []models.Comment `json:"comments"`
	}{
		Metadata: result.Metadata(),
		Comments: result.Comments,
	}
	if payload.Comments == nil {
		payload.Comments = []models.Comment{}
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outputPath, append(data, '\n'), 0o644)
}

// ExportJSONL exports comments as newline-delimited JSON.
func ExportJSONL(comments []models.Comment, outputPath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer f.Close()

	bw := bufio.NewWriter(f)
	for _, c := range comments {
		line, err := json.Marshal(c)
		if err != nil {
			return err
		}
		if _, err := bw.Write(line); err != nil {
			return err
		}
		if err := bw.WriteByte('\n'); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// ExportExcel exports comments and a summary sheet to a styled .xlsx workbook.
func ExportExcel(result *models.ScrapeResult, outputPath string) error {
	return ExportExcelWithOptions(result, outputPath, ExportOptions{})
}

// ExportExcelWithOptions exports comments and summary metadata with optional triage columns and filter/anonymization notes.
func ExportExcelWithOptions(result *models.ScrapeResult, outputPath string, opts ExportOptions) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}

	wb := excelize.NewFile()
	defer wb.Close()

	const commentsSheet = "Comments"
	const summarySheet = "Summary"

	defaultSheet := wb.GetSheetName(0)
	if err := wb.SetSheetName(defaultSheet, commentsSheet); err != nil {
		return err
	}

	headerStyle, err := wb.NewStyle(&excelize.Style{
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#1F2937"}, Pattern: 1},
		Font: &excelize.Font{Family: "Calibri", Size: 11, Bold: true, Color: "#FFFFFF"},
		Alignment: &excelize.Alignment{
			Horizontal: "left",
			Vertical:   "center",
		},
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

	includeTriage := len(opts.TriageTags) > 0
	cols := make([]string, len(ExportColumns))
	copy(cols, ExportColumns)
	if includeTriage {
		cols = append(cols, "triage_tag", "triage_note")
	}

	// Header row
	for colIdx, colName := range cols {
		cell, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
		_ = wb.SetCellValue(commentsSheet, cell, colName)
		_ = wb.SetCellStyle(commentsSheet, cell, cell, headerStyle)
	}

	// Data rows
	for i, c := range result.Comments {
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
		if includeTriage {
			info := opts.TriageTags[c.ID]
			vals = append(vals, sanitizeExcelString(info.Tag), sanitizeExcelString(info.Note))
		}
		for colIdx, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowNum)
			_ = wb.SetCellValue(commentsSheet, cell, v)
			if cols[colIdx] == "text" || cols[colIdx] == "triage_note" {
				_ = wb.SetCellStyle(commentsSheet, cell, cell, wrapStyle)
			} else {
				_ = wb.SetCellStyle(commentsSheet, cell, cell, topStyle)
			}
		}
	}

	// Freeze top row and enable auto-filter
	_ = wb.SetPanes(commentsSheet, &excelize.Panes{
		Freeze:      true,
		Split:       false,
		XSplit:      0,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})
	lastCol, _ := excelize.ColumnNumberToName(len(cols))
	lastRow := len(result.Comments) + 1
	if lastRow < 1 {
		lastRow = 1
	}
	_ = wb.AutoFilter(commentsSheet, fmt.Sprintf("A1:%s%d", lastCol, lastRow), nil)

	widths := map[string]float64{
		"id":             20,
		"parent_id":      20,
		"is_reply":       10,
		"username":       22,
		"full_name":      24,
		"user_id":        16,
		"is_verified":    12,
		"text":           60,
		"created_at":     22,
		"like_count":     12,
		"reply_count":    12,
		"post_shortcode": 16,
		"post_url":       38,
		"triage_tag":     18,
		"triage_note":    42,
	}
	for colIdx, colName := range cols {
		colLetter, _ := excelize.ColumnNumberToName(colIdx + 1)
		w := widths[colName]
		if w == 0 {
			w = 16
		}
		_ = wb.SetColWidth(commentsSheet, colLetter, colLetter, w)
	}

	// Summary sheet
	if _, err := wb.NewSheet(summarySheet); err != nil {
		return err
	}
	_ = wb.SetCellValue(summarySheet, "A1", "Metric")
	_ = wb.SetCellValue(summarySheet, "B1", "Value")
	_ = wb.SetCellStyle(summarySheet, "A1", "B1", headerStyle)

	meta := result.Metadata()
	warningsStr := "None"
	if len(meta.Warnings) > 0 {
		warningsStr = strings.Join(meta.Warnings, "; ")
	}
	var totalReportedVal any = ""
	if meta.TotalReportedCount != nil {
		totalReportedVal = *meta.TotalReportedCount
	}

	summaryRows := [][2]any{
		{"post_url", sanitizeExcelString(meta.PostURL)},
		{"shortcode", sanitizeExcelString(meta.Shortcode)},
		{"media_id", sanitizeExcelString(meta.MediaID)},
		{"engine_used", sanitizeExcelString(meta.EngineUsed)},
		{"scraped_count", meta.ScrapedCount},
		{"reply_count", meta.ReplyCount},
		{"unique_users", meta.UniqueUsers},
		{"total_reported_count", totalReportedVal},
		{"elapsed_seconds", meta.ElapsedSeconds},
		{"warnings", sanitizeExcelString(warningsStr)},
	}
	if opts.Anonymize {
		summaryRows = append(summaryRows, [2]any{"anonymized", true})
	}
	if strings.TrimSpace(opts.FilterLabel) != "" {
		summaryRows = append(summaryRows, [2]any{"filter_label", sanitizeExcelString(opts.FilterLabel)})
	}
	if top := result.TopComment(); top != nil {
		summaryRows = append(summaryRows,
			[2]any{"top_comment_user", sanitizeExcelString(top.Username)},
			[2]any{"top_comment_likes", top.LikeCount},
			[2]any{"top_comment_text", sanitizeExcelString(top.Text)},
		)
	}

	for i, row := range summaryRows {
		r := i + 2
		_ = wb.SetCellValue(summarySheet, fmt.Sprintf("A%d", r), row[0])
		_ = wb.SetCellValue(summarySheet, fmt.Sprintf("B%d", r), row[1])
	}
	_ = wb.SetColWidth(summarySheet, "A", "A", 24)
	_ = wb.SetColWidth(summarySheet, "B", "B", 64)

	return wb.SaveAs(outputPath)
}
