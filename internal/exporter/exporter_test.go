package exporter

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/AgiMaulana/discoursa/internal/models"
)

func sampleResult() *models.ScrapeResult {
	total := 2
	return &models.ScrapeResult{
		PostURL:            "https://www.instagram.com/p/CBHH2KjI6BW/",
		Shortcode:          "CBHH2KjI6BW",
		MediaID:            "2325782468740481110",
		EngineUsed:         "api",
		TotalReportedCount: &total,
		ElapsedSeconds:     1.23,
		Comments: []models.Comment{
			{
				ID:            "1",
				Username:      "alice",
				FullName:      "Alice",
				Text:          "Hello\x00World",
				CreatedAt:     "2024-01-01T00:00:00Z",
				LikeCount:     10,
				PostShortcode: "CBHH2KjI6BW",
				PostURL:       "https://www.instagram.com/p/CBHH2KjI6BW/",
			},
			{
				ID:            "2",
				ParentID:      "1",
				IsReply:       true,
				Username:      "bob",
				Text:          "Reply here",
				LikeCount:     2,
				PostShortcode: "CBHH2KjI6BW",
				PostURL:       "https://www.instagram.com/p/CBHH2KjI6BW/",
			},
		},
	}
}

func TestExportAllFormats(t *testing.T) {
	tmp := t.TempDir()
	base := filepath.Join(tmp, "comments")

	written, err := ExportResult(sampleResult(), base, SupportedFormats)
	if err != nil {
		t.Fatalf("ExportResult error: %v", err)
	}
	if len(written) != 4 {
		t.Fatalf("got %d files, want 4", len(written))
	}

	// Verify Excel workbook
	wb, err := excelize.OpenFile(base + ".xlsx")
	if err != nil {
		t.Fatalf("OpenFile xlsx error: %v", err)
	}
	defer wb.Close()
	rows, err := wb.GetRows("Comments")
	if err != nil {
		t.Fatalf("GetRows Comments error: %v", err)
	}
	if len(rows) != 3 {
		t.Errorf("got %d rows in Comments sheet, want 3 (header + 2 comments)", len(rows))
	}
	summaryRows, err := wb.GetRows("Summary")
	if err != nil || len(summaryRows) < 5 {
		t.Errorf("Summary sheet missing or empty: err=%v rows=%d", err, len(summaryRows))
	}

	// Verify CSV has UTF-8 BOM
	csvBytes, err := os.ReadFile(base + ".csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(csvBytes) < 3 || csvBytes[0] != 0xEF || csvBytes[1] != 0xBB || csvBytes[2] != 0xBF {
		t.Errorf("CSV missing UTF-8 BOM")
	}

	// Verify JSON
	jsonBytes, err := os.ReadFile(base + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(jsonBytes, &parsed); err != nil {
		t.Fatalf("invalid JSON export: %v", err)
	}

	// Verify JSONL
	jsonlBytes, err := os.ReadFile(base + ".jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(jsonlBytes)), "\n")
	if len(lines) != 2 {
		t.Errorf("got %d JSONL lines, want 2", len(lines))
	}
}

func TestAnonymizeCommentsAndCuratedExport(t *testing.T) {
	comments := []models.Comment{
		{
			ID:        "101",
			Username:  "Alice_Real",
			FullName:  "Alice Wonderland",
			UserID:    "9001",
			Text:      "Tagging @bob_real and @external_friend!",
			LikeCount: 15,
		},
		{
			ID:       "102",
			ParentID: "101",
			IsReply:  true,
			Username: "bob_real",
			FullName: "Bob Builder",
			UserID:   "9002",
			Text:     "Thanks @alice_real!",
		},
	}

	anon := AnonymizeComments(comments)
	if len(anon) != 2 {
		t.Fatalf("got %d anonymized comments, want 2", len(anon))
	}
	if anon[0].Username != "user_001" || anon[1].Username != "user_002" {
		t.Errorf("unexpected pseudonyms: %q, %q", anon[0].Username, anon[1].Username)
	}
	if anon[0].FullName != "" || anon[0].UserID != "" {
		t.Errorf("expected full_name and user_id cleared, got %q / %q", anon[0].FullName, anon[0].UserID)
	}
	if !strings.Contains(anon[0].Text, "@user_002") || !strings.Contains(anon[0].Text, "@external_friend") {
		t.Errorf("unexpected anonymized mention replacement: %q", anon[0].Text)
	}
	if !strings.Contains(anon[1].Text, "@user_001") {
		t.Errorf("expected case-insensitive mention replacement, got %q", anon[1].Text)
	}
	// Ensure original slice was not mutated
	if comments[0].Username != "Alice_Real" {
		t.Fatalf("original comments slice was mutated")
	}

	dir := t.TempDir()
	res := &models.ScrapeResult{
		Shortcode: "TEST123",
		PostURL:   "https://www.instagram.com/p/TEST123/",
		Comments:  comments,
	}
	outPath := filepath.Join(dir, "curated")
	files, err := ExportResultWithOptions(res, outPath, []models.ExportFormat{models.FormatXLSX, models.FormatCSV}, ExportOptions{
		Anonymize:   true,
		FilterLabel: "Buying Intent",
		TriageTags: map[string]TriageExportInfo{
			"101": {Tag: "lead", Note: "Follow up in DM"},
		},
	})
	if err != nil {
		t.Fatalf("ExportResultWithOptions error: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 exported files, got %d", len(files))
	}

	csvData, err := os.ReadFile(filepath.Join(dir, "curated.csv"))
	if err != nil {
		t.Fatal(err)
	}
	csvStr := string(csvData)
	if strings.Contains(csvStr, "Alice_Real") || !strings.Contains(csvStr, "user_001") {
		t.Errorf("CSV export should be anonymized: %s", csvStr)
	}
	if !strings.Contains(csvStr, "triage_tag,triage_note") || !strings.Contains(csvStr, "Follow up in DM") {
		t.Errorf("CSV export missing triage columns: %s", csvStr)
	}
}

func TestCampaignWorkbookExport(t *testing.T) {
	r1 := &models.ScrapeResult{
		Shortcode: "POST_A",
		PostURL:   "https://www.instagram.com/p/POST_A/",
		Comments: []models.Comment{
			{ID: "1", Username: "u1", Text: "How much is this?", LikeCount: 20, PostShortcode: "POST_A", PostURL: "https://www.instagram.com/p/POST_A/"},
			{ID: "2", Username: "u2", Text: "🔥🔥🔥", LikeCount: 0, PostShortcode: "POST_A", PostURL: "https://www.instagram.com/p/POST_A/"},
		},
	}
	r2 := &models.ScrapeResult{
		Shortcode: "POST_B",
		PostURL:   "https://www.instagram.com/p/POST_B/",
		Comments: []models.Comment{
			{ID: "3", Username: "u3", Text: "Love this design!", LikeCount: 50, PostShortcode: "POST_B", PostURL: "https://www.instagram.com/p/POST_B/"},
		},
	}

	s1 := ComputePostSummary(r1)
	s2 := ComputePostSummary(r2)
	if s1.QuestionCount != 1 || s1.NoiseCount != 1 || s1.AvgLikes != 10 {
		t.Fatalf("unexpected PostSummary s1: %+v", s1)
	}
	if s2.TopCommentUser != "u3" || s2.TopCommentLikes != 50 {
		t.Fatalf("unexpected PostSummary s2: %+v", s2)
	}

	camp := &CampaignResult{
		CampaignName:     "Spring Launch",
		CreatedAt:        "2026-12-20T00:00:00Z",
		Posts:            []PostSummary{s1, s2},
		CombinedComments: append(append([]models.Comment{}, r1.Comments...), r2.Comments...),
		ElapsedSeconds:   4.5,
	}

	dir := t.TempDir()
	outBase := filepath.Join(dir, "spring_campaign")
	files, err := ExportCampaign(camp, outBase, []models.ExportFormat{models.FormatXLSX, models.FormatCSV, models.FormatJSON}, ExportOptions{Anonymize: true})
	if err != nil {
		t.Fatalf("ExportCampaign error: %v", err)
	}
	if len(files) != 3 {
		t.Fatalf("expected 3 files, got %d", len(files))
	}

	wb, err := excelize.OpenFile(filepath.Join(dir, "spring_campaign.xlsx"))
	if err != nil {
		t.Fatalf("open campaign xlsx: %v", err)
	}
	defer wb.Close()

	sheets := wb.GetSheetList()
	if len(sheets) != 3 || sheets[0] != "Campaign Comparison" || sheets[1] != "All Comments" || sheets[2] != "Summary" {
		t.Fatalf("unexpected sheets: %v", sheets)
	}
	rows, err := wb.GetRows("Campaign Comparison")
	if err != nil || len(rows) != 3 {
		t.Fatalf("expected 3 rows in Campaign Comparison (header + 2 posts), got %d err=%v", len(rows), err)
	}
	allRows, err := wb.GetRows("All Comments")
	if err != nil || len(allRows) != 4 {
		t.Fatalf("expected 4 rows in All Comments (header + 3 comments), got %d err=%v", len(allRows), err)
	}
	if allRows[1][3] != "user_001" {
		t.Errorf("expected anonymized username user_001 in All Comments, got %q", allRows[1][3])
	}
}
