package reports

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// ExportManifest records exported artifact locations, formats, warnings, and partial errors.
type ExportManifest struct {
	ExportedAt string            `json:"exported_at"`
	OutputDir  string            `json:"output_dir"`
	Files      map[string]string `json:"files"`
	Warnings   []string          `json:"warnings,omitempty"`
	Errors     map[string]string `json:"errors,omitempty"`
}

func sanitizeSpreadsheetCell(s string) string {
	if s == "" {
		return s
	}
	trimmed := strings.TrimLeft(s, " \t\r\n")
	if len(trimmed) > 0 && (trimmed[0] == '=' || trimmed[0] == '+' || trimmed[0] == '-' || trimmed[0] == '@') {
		return "'" + s
	}
	return s
}

// RenderReportXLSX writes a reconciled styled Excel workbook from ReportData.
func RenderReportXLSX(rep ReportData, outputPath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	wb := excelize.NewFile()
	defer wb.Close()

	// Sheet 1: Executive Summary & KPIs
	const s1 = "Report Summary"
	_ = wb.SetSheetName(wb.GetSheetName(0), s1)
	_ = wb.SetCellValue(s1, "A1", "Field")
	_ = wb.SetCellValue(s1, "B1", "Value")
	_ = wb.SetCellValue(s1, "C1", "Notes")
	row := 2
	metaRows := reportMetadataRows(rep)
	for _, mr := range metaRows {
		_ = wb.SetCellValue(s1, fmt.Sprintf("A%d", row), mr[0])
		_ = wb.SetCellValue(s1, fmt.Sprintf("B%d", row), sanitizeSpreadsheetCell(mr[1]))
		_ = wb.SetCellValue(s1, fmt.Sprintf("C%d", row), sanitizeSpreadsheetCell(mr[2]))
		row++
	}
	for _, k := range rep.KPIs {
		_ = wb.SetCellValue(s1, fmt.Sprintf("A%d", row), k.Label)
		_ = wb.SetCellValue(s1, fmt.Sprintf("B%d", row), sanitizeSpreadsheetCell(k.Value))
		_ = wb.SetCellValue(s1, fmt.Sprintf("C%d", row), sanitizeSpreadsheetCell(k.Subtext))
		row++
	}
	for i, b := range rep.ExecutiveSummary {
		_ = wb.SetCellValue(s1, fmt.Sprintf("A%d", row), fmt.Sprintf("Executive Bullet %d", i+1))
		_ = wb.SetCellValue(s1, fmt.Sprintf("B%d", row), sanitizeSpreadsheetCell(b))
		row++
	}
	for i, m := range rep.CoverageMethodology {
		_ = wb.SetCellValue(s1, fmt.Sprintf("A%d", row), fmt.Sprintf("Methodology %d", i+1))
		_ = wb.SetCellValue(s1, fmt.Sprintf("B%d", row), sanitizeSpreadsheetCell(m))
		row++
	}

	// Sheet per report table
	for idx, tbl := range rep.Tables {
		sheetName := tbl.Title
		if len(sheetName) > 28 {
			sheetName = sheetName[:28]
		}
		if sheetName == "" || sheetName == s1 {
			sheetName = fmt.Sprintf("Table %d", idx+1)
		}
		_, _ = wb.NewSheet(sheetName)
		for c, h := range tbl.Headers {
			cell, _ := excelize.CoordinatesToCellName(c+1, 1)
			_ = wb.SetCellValue(sheetName, cell, h)
		}
		for r, rVals := range tbl.Rows {
			for c, v := range rVals {
				cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
				_ = wb.SetCellValue(sheetName, cell, sanitizeSpreadsheetCell(v))
			}
		}
	}

	// Evidence Quotes sheet
	if len(rep.Quotes) > 0 {
		const sQ = "Evidence Quotes"
		_, _ = wb.NewSheet(sQ)
		for c, h := range []string{"CommentID", "Author", "Likes", "Shortcode", "Text"} {
			cell, _ := excelize.CoordinatesToCellName(c+1, 1)
			_ = wb.SetCellValue(sQ, cell, h)
		}
		for r, q := range rep.Quotes {
			_ = wb.SetCellValue(sQ, fmt.Sprintf("A%d", r+2), sanitizeSpreadsheetCell(q.CommentID))
			_ = wb.SetCellValue(sQ, fmt.Sprintf("B%d", r+2), sanitizeSpreadsheetCell(q.Author))
			_ = wb.SetCellValue(sQ, fmt.Sprintf("C%d", r+2), q.Likes)
			_ = wb.SetCellValue(sQ, fmt.Sprintf("D%d", r+2), sanitizeSpreadsheetCell(q.Shortcode))
			_ = wb.SetCellValue(sQ, fmt.Sprintf("E%d", r+2), sanitizeSpreadsheetCell(q.Text))
		}
	}

	return wb.SaveAs(outputPath)
}

// reportMetadataRows returns the shared scope, freshness, sample, and anonymization rows
// rendered identically by XLSX and CSV exports.
func reportMetadataRows(rep ReportData) [][3]string {
	scopeSummary := "Workspace-wide (scope metadata unavailable)"
	collected := "snapshot collected dates unavailable"
	collectedDates := "—"
	commentDates := "—"
	if rep.Scope != nil {
		if rep.Scope.Summary != "" {
			scopeSummary = rep.Scope.Summary
		}
		if rep.Scope.CollectedFrom != "" || rep.Scope.CollectedTo != "" {
			collected = orDash(rep.Scope.CollectedFrom) + " → " + orDash(rep.Scope.CollectedTo)
			collectedDates = collected
		}
		if rep.Scope.DateFrom != "" || rep.Scope.DateTo != "" {
			commentDates = orDash(rep.Scope.DateFrom) + " → " + orDash(rep.Scope.DateTo)
		}
	}
	anonymized := "OFF"
	if rep.Anonymized {
		anonymized = "ON"
	}
	freshness := "Frozen snapshot data (not live Instagram feeds)"
	if collectedDates != "—" {
		freshness = "Snapshots collected " + collectedDates + " — frozen snapshot data, not live Instagram feeds"
	}
	rows := [][3]string{
		{"Title", rep.Title, ""},
		{"Subtitle", rep.Subtitle, ""},
		{"Workspace", rep.WorkspaceName, ""},
		{"Report Type", rep.ReportType, ""},
		{"Metric Version", rep.MetricVersion, ""},
		{"Generated At", rep.GeneratedAt, ""},
		{"Scope", scopeSummary, ""},
		{"Comment Dates", commentDates, ""},
		{"Collected Date Range", collected, ""},
		{"Freshness", freshness, ""},
		{"Anonymized", anonymized, ""},
	}
	return rows
}

// RenderReportCSV writes a flat CSV summary of KPIs and supporting tables from ReportData.
func RenderReportCSV(rep ReportData, outputPath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"Section", "Label", "Value", "Detail"})
	for _, mr := range reportMetadataRows(rep) {
		_ = w.Write([]string{"Metadata", sanitizeSpreadsheetCell(mr[0]), sanitizeSpreadsheetCell(mr[1]), sanitizeSpreadsheetCell(mr[2])})
	}
	for i, m := range rep.CoverageMethodology {
		_ = w.Write([]string{"Methodology", fmt.Sprintf("Methodology %d", i+1), sanitizeSpreadsheetCell(m), ""})
	}
	for _, k := range rep.KPIs {
		_ = w.Write([]string{"KPI", sanitizeSpreadsheetCell(k.Label), sanitizeSpreadsheetCell(k.Value), sanitizeSpreadsheetCell(k.Subtext)})
	}
	for _, q := range rep.Quotes {
		_ = w.Write([]string{"Quote", sanitizeSpreadsheetCell(q.Author), strconv.Itoa(q.Likes), sanitizeSpreadsheetCell(q.Text)})
	}
	w.Flush()
	return w.Error()
}

// ExportReportBundle exports ReportData to all requested formats ("pdf", "pptx", "xlsx", "csv")
// with non-colliding filenames and partial-failure isolation (valid files are never deleted on error).
func ExportReportBundle(rep ReportData, outputDir string, formats []string) (ExportManifest, error) {
	manifest := ExportManifest{
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		OutputDir:  outputDir,
		Files:      map[string]string{},
		Errors:     map[string]string{},
	}
	if strings.TrimSpace(outputDir) == "" {
		return manifest, errors.New("output folder is required")
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return manifest, fmt.Errorf("cannot create output folder %q: %w", outputDir, err)
	}
	if len(formats) == 0 {
		formats = []string{"pdf", "pptx", "xlsx"}
	}

	baseName := sanitizeFileBase(rep.Title) + "_" + time.Now().Format("20060102_150405")
	if rep.Anonymized {
		baseName += "_anon"
	}

	for _, rawFmt := range formats {
		f := strings.ToLower(strings.TrimSpace(rawFmt))
		switch f {
		case "pdf":
			target := resolveNonCollidingPath(outputDir, baseName, "pdf")
			warns, err := RenderPDF(rep, target)
			manifest.Warnings = append(manifest.Warnings, warns...)
			if err != nil {
				manifest.Errors["pdf"] = err.Error()
			} else {
				manifest.Files["pdf"] = target
			}
		case "pptx":
			target := resolveNonCollidingPath(outputDir, baseName, "pptx")
			warns, err := RenderPPTX(rep, target)
			manifest.Warnings = append(manifest.Warnings, warns...)
			if err != nil {
				manifest.Errors["pptx"] = err.Error()
			} else {
				manifest.Files["pptx"] = target
			}
		case "xlsx":
			target := resolveNonCollidingPath(outputDir, baseName, "xlsx")
			if err := RenderReportXLSX(rep, target); err != nil {
				manifest.Errors["xlsx"] = err.Error()
			} else {
				manifest.Files["xlsx"] = target
			}
		case "csv":
			target := resolveNonCollidingPath(outputDir, baseName, "csv")
			if err := RenderReportCSV(rep, target); err != nil {
				manifest.Errors["csv"] = err.Error()
			} else {
				manifest.Files["csv"] = target
			}
		default:
			manifest.Errors[f] = fmt.Sprintf("unsupported report format %q", f)
		}
	}

	if len(manifest.Files) == 0 && len(manifest.Errors) > 0 {
		return manifest, errors.New("all report export formats failed; inspect manifest errors")
	}
	return manifest, nil
}
