package reports

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/campaigns"
	"github.com/AgiMaulana/discoursa/internal/models"
	datascope "github.com/AgiMaulana/discoursa/internal/scope"
	"github.com/AgiMaulana/discoursa/internal/store"
	"github.com/xuri/excelize/v2"
)

func assertContainsAll(t *testing.T, label, haystack string, needles []string) {
	t.Helper()
	for _, n := range needles {
		if !strings.Contains(haystack, n) {
			t.Errorf("%s missing expected text %q", label, n)
		}
	}
}

func zipXMLText(t *testing.T, path string) string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open zip %s: %v", path, err)
	}
	defer zr.Close()
	var b strings.Builder
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".xml") && !strings.HasSuffix(f.Name, ".rels") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, err)
		}
		data, _ := io.ReadAll(rc)
		rc.Close()
		b.Write(data)
		b.WriteByte('\n')
	}
	return b.String()
}

func createTinyPNG(t *testing.T, dir string) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{245, 183, 0, 255})
		}
	}
	p := filepath.Join(dir, "logo.png")
	f, err := os.Create(p)
	if err != nil {
		t.Fatalf("create logo png: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return p
}

func TestUnifiedReportExportPDFPPTXXLSXAndAnonymization(t *testing.T) {
	tmp := t.TempDir()
	logoPath := createTinyPNG(t, tmp)

	comments := []models.Comment{
		{ID: "c1", UserID: "1", Username: "real_client_fan", Text: "Love this serum! Where to buy @secret_friend?", LikeCount: 24, PostShortcode: "P1"},
		{ID: "c2", UserID: "2", Username: "second_buyer", Text: "Harga berapa kak?", LikeCount: 10, PostShortcode: "P2"},
	}
	sum := analytics.ComputeAudienceSummary(comments, nil, "")
	strat := campaigns.EvaluateCampaignGroups([]campaigns.GroupInput{
		{GroupID: "g1", GroupName: "KOL A", Role: "creator", Comments: comments[:1], Metrics: []store.BusinessMetric{{MetricName: "collaboration_fee", Value: 1000000, Currency: "IDR"}}},
		{GroupID: "g2", GroupName: "KOL B", Role: "creator", Comments: comments[1:]},
	}, "")

	scope := datascope.Build(datascope.KindSnapshots, true, []store.Snapshot{
		{ID: "s1", Shortcode: "P1", CollectedAt: "2026-12-01T10:00:00Z"},
		{ID: "s2", Shortcode: "P2", CollectedAt: "2026-12-02T09:00:00Z"},
	}, comments)
	scopeLabel := "Selected scope (2 snapshots)"
	collectedRange := "2026-12-01T10:00:00Z → 2026-12-02T09:00:00Z"

	rep := BuildReportData(BuildInput{
		Scope:         &scope,
		ReportType:    "campaign_recap",
		Title:         "Q4 Skincare Campaign Recap",
		WorkspaceName: "Acme Client",
		Anonymize:     true,
		Brand: store.BrandProfile{
			Name:           "Acme Brand",
			LogoPath:       logoPath,
			PrimaryColor:   "#111111",
			SecondaryColor: "#F5B700",
			AccentColor:    "#E11D48",
			ReportFooter:   "Confidential — Acme Client",
		},
		Summary:  sum,
		Overlap:  strat.Overlap,
		Strategy: strat,
		Comments: comments,
	})

	outDir := filepath.Join(tmp, "exports")
	manifest, err := ExportReportBundle(rep, outDir, []string{"pdf", "pptx", "xlsx", "csv"})
	if err != nil {
		t.Fatalf("ExportReportBundle failed: %v (manifest=%+v)", err, manifest)
	}
	if len(manifest.Files) != 4 {
		t.Fatalf("expected 4 exported formats, got %+v", manifest.Files)
	}

	// 1. Validate PDF magic, EOF, xref, and zero leaked handles
	pdfBytes, err := os.ReadFile(manifest.Files["pdf"])
	if err != nil {
		t.Fatalf("read pdf: %v", err)
	}
	pdfStr := string(pdfBytes)
	if !strings.HasPrefix(pdfStr, "%PDF-1.4") || !strings.Contains(pdfStr, "%%EOF") || !strings.Contains(pdfStr, "xref") {
		t.Fatalf("PDF structure invalid")
	}
	if strings.Contains(pdfStr, "real_client_fan") || strings.Contains(pdfStr, "secret_friend") {
		t.Fatalf("PDF leaked unredacted handle when anonymize=true!")
	}
	assertContainsAll(t, "PDF", pdfStr, []string{
		"Scope: Selected scope",
		"2 snapshots",
		"Collection Freshness",
		"2026-12-01",
		"2026-12-02",
		"Sample Size: 2 observed comments",
		"Privacy Mode: Anonymized",
	})

	// 2. Validate PPTX ZIP archive, XML well-formedness, editable text, native table, logo media, and zero leaked handles
	zr, err := zip.OpenReader(manifest.Files["pptx"])
	if err != nil {
		t.Fatalf("open pptx zip: %v", err)
	}
	defer zr.Close()

	var foundLogo, foundTable, foundTitle bool
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, err)
		}
		data, _ := io.ReadAll(rc)
		rc.Close()

		if f.Name == "ppt/media/logo.png" {
			foundLogo = true
			continue
		}
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			dec := xml.NewDecoder(bytes.NewReader(data))
			for {
				_, derr := dec.Token()
				if derr == io.EOF {
					break
				}
				if derr != nil {
					t.Fatalf("invalid XML in PPTX entry %s: %v", f.Name, derr)
				}
			}
			s := string(data)
			if strings.Contains(s, "real_client_fan") || strings.Contains(s, "secret_friend") {
				t.Fatalf("PPTX entry %s leaked unredacted handle!", f.Name)
			}
			if strings.Contains(s, "Q4 Skincare Campaign Recap") {
				foundTitle = true
			}
			if strings.Contains(s, "<a:tbl>") {
				foundTable = true
			}
		}
	}
	if !foundLogo || !foundTitle || !foundTable {
		t.Fatalf("PPTX missing expected parts: logo=%v title=%v table=%v", foundLogo, foundTitle, foundTable)
	}
	pptxText := zipXMLText(t, manifest.Files["pptx"])
	assertContainsAll(t, "PPTX", pptxText, []string{
		scopeLabel,
		"Collection Freshness",
		"2026-12-01",
		"2026-12-02",
		"Sample Size: 2 observed comments",
		"Privacy Mode: Anonymized",
	})

	// XLSX must carry scope, freshness, sample, methodology, and anonymization metadata rows.
	wb, err := excelize.OpenFile(manifest.Files["xlsx"])
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer wb.Close()
	xlsxRows, err := wb.GetRows("Report Summary")
	if err != nil {
		t.Fatalf("read xlsx rows: %v", err)
	}
	var xlsxText strings.Builder
	for _, r := range xlsxRows {
		xlsxText.WriteString(strings.Join(r, " | "))
		xlsxText.WriteByte('\n')
	}
	assertContainsAll(t, "XLSX", xlsxText.String(), []string{
		scopeLabel,
		"Collected Date Range",
		collectedRange,
		"Freshness",
		"Anonymized | ON",
		"Sample Size: 2 observed comments",
		"Privacy Mode: Anonymized",
		"Methodology 1",
	})

	// CSV must include metadata/methodology rows before KPIs.
	csvBytes, err := os.ReadFile(manifest.Files["csv"])
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	csvStr := string(csvBytes)
	assertContainsAll(t, "CSV", csvStr, []string{
		"Metadata,Title,Q4 Skincare Campaign Recap",
		`Metadata,Scope,"` + scopeLabel,
		"Metadata,Collected Date Range," + collectedRange,
		`Metadata,Freshness,"Snapshots collected ` + collectedRange,
		"Metadata,Anonymized,ON",
		`Methodology,Methodology 1,"Scope: ` + scopeLabel,
		"Sample Size: 2 observed comments",
		"Privacy Mode: Anonymized",
	})
	if strings.Index(csvStr, "Metadata,Title") > strings.Index(csvStr, "KPI,Observed Comments") {
		t.Fatalf("CSV metadata rows must precede KPI rows")
	}
	if strings.Contains(csvStr, "real_client_fan") || strings.Contains(csvStr, "secret_friend") {
		t.Fatalf("CSV leaked unredacted handle when anonymize=true!")
	}
	if strings.Contains(xlsxText.String(), "real_client_fan") || strings.Contains(xlsxText.String(), "secret_friend") {
		t.Fatalf("XLSX leaked unredacted handle when anonymize=true!")
	}

	// 3. Test graceful missing logo warning & collision-free naming
	repMissingLogo := rep
	repMissingLogo.Brand.LogoPath = filepath.Join(tmp, "does_not_exist.png")
	manifest2, err := ExportReportBundle(repMissingLogo, outDir, []string{"pdf", "pptx"})
	if err != nil || len(manifest2.Files) != 2 || len(manifest2.Warnings) < 2 {
		t.Fatalf("missing logo should warn gracefully without failing export: manifest=%+v err=%v", manifest2, err)
	}
	if manifest2.Files["pdf"] == manifest.Files["pdf"] {
		t.Fatalf("duplicate export must not overwrite existing valid report file")
	}
}
