package reports

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// hexToRGB converts "#RRGGBB" to 0..1 PDF RGB floats.
func hexToRGB(hex string) (float64, float64, float64) {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return 0.07, 0.07, 0.07
	}
	r, err1 := strconv.ParseInt(h[0:2], 16, 64)
	g, err2 := strconv.ParseInt(h[2:4], 16, 64)
	b, err3 := strconv.ParseInt(h[4:6], 16, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0.07, 0.07, 0.07
	}
	return float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0
}

// pdfEscape sanitizes text to printable WinAnsi/ASCII and escapes PDF literal string delimiters.
func pdfEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '(':
			b.WriteString(`\(`)
		case r == ')':
			b.WriteString(`\)`)
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case r >= 32 && r <= 126:
			b.WriteRune(r)
		case r == '—' || r == '–':
			b.WriteByte('-')
		case r == '“' || r == '”':
			b.WriteByte('"')
		case r == '‘' || r == '’':
			b.WriteByte('\'')
		case r == '·' || r == '•':
			b.WriteString(" - ")
		default:
			// Keep readable placeholder for non-Latin/emoji in Type1 Helvetica stream
			if r > 127 && r < 256 {
				b.WriteByte(byte(r))
			}
		}
	}
	return b.String()
}

func wrapLines(s string, maxChars int) []string {
	if maxChars < 10 {
		maxChars = 10
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	cur := words[0]
	for _, w := range words[1:] {
		if len(cur)+1+len(w) <= maxChars {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			if len(w) > maxChars {
				cur = w[:maxChars]
			} else {
				cur = w
			}
		}
	}
	lines = append(lines, cur)
	return lines
}

type pdfDoc struct {
	pages   []bytes.Buffer
	cur     *bytes.Buffer
	y       float64
	pageW   float64
	pageH   float64
	marginX float64
	footer  string
}

func newPDFDoc(footer string) *pdfDoc {
	d := &pdfDoc{pageW: 612, pageH: 792, marginX: 44, footer: footer}
	d.newPage()
	return d
}

func (d *pdfDoc) newPage() {
	d.pages = append(d.pages, bytes.Buffer{})
	d.cur = &d.pages[len(d.pages)-1]
	d.y = d.pageH - 48
}

func (d *pdfDoc) ensureSpace(needed float64) {
	if d.y-needed < 58 {
		d.newPage()
	}
}

func (d *pdfDoc) setFillRGB(r, g, b float64) {
	fmt.Fprintf(d.cur, "%.3f %.3f %.3f rg\n", r, g, b)
}

func (d *pdfDoc) setStrokeRGB(r, g, b float64) {
	fmt.Fprintf(d.cur, "%.3f %.3f %.3f RG\n", r, g, b)
}

func (d *pdfDoc) drawRect(x, y, w, h float64, fill, stroke bool) {
	fmt.Fprintf(d.cur, "%.2f %.2f %.2f %.2f re ", x, y, w, h)
	switch {
	case fill && stroke:
		fmt.Fprintln(d.cur, "B")
	case fill:
		fmt.Fprintln(d.cur, "f")
	default:
		fmt.Fprintln(d.cur, "S")
	}
}

func (d *pdfDoc) drawText(font string, size float64, x, y float64, text string) {
	fmt.Fprintf(d.cur, "BT /%s %.1f Tf %.2f %.2f Td (%s) Tj ET\n", font, size, x, y, pdfEscape(text))
}

func (d *pdfDoc) addSectionHeading(title string, accentRGB [3]float64) {
	d.ensureSpace(34)
	d.y -= 8
	d.setFillRGB(accentRGB[0], accentRGB[1], accentRGB[2])
	d.drawRect(d.marginX, d.y-2, 4, 14, true, false)
	d.setFillRGB(0.07, 0.07, 0.07)
	d.drawText("F2", 13, d.marginX+10, d.y, title)
	d.y -= 18
}

// RenderPDF writes a clean, multi-page branded PDF 1.4 report to outputPath.
// Returns any non-fatal warnings (e.g. missing optional logo).
func RenderPDF(rep ReportData, outputPath string) ([]string, error) {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return nil, err
	}
	var warnings []string
	if strings.TrimSpace(rep.Brand.LogoPath) != "" {
		if _, _, err := ValidateLogoFile(rep.Brand.LogoPath); err != nil {
			warnings = append(warnings, fmt.Sprintf("Logo skipped in PDF: %v", err))
		}
	}

	pr, pg, pb := hexToRGB(rep.Brand.PrimaryColor)
	sr, sg, sb := hexToRGB(rep.Brand.SecondaryColor)
	ar, ag, ab := hexToRGB(rep.Brand.AccentColor)

	footer := rep.Brand.ReportFooter
	if footer == "" {
		footer = fmt.Sprintf("%s · Discoursa Local Toolkit", rep.WorkspaceName)
	}

	doc := newPDFDoc(footer)

	// Header Banner
	doc.setFillRGB(sr, sg, sb)
	doc.drawRect(0, doc.pageH-84, doc.pageW, 84, true, false)
	doc.setFillRGB(pr, pg, pb)
	doc.drawRect(0, doc.pageH-86, doc.pageW, 2, true, false)
	doc.drawText("F2", 18, doc.marginX, doc.pageH-42, rep.Title)
	sub := rep.Subtitle
	if sub == "" {
		sub = fmt.Sprintf("%s · %s · Generated %s", rep.WorkspaceName, strings.ReplaceAll(rep.ReportType, "_", " "), rep.GeneratedAt)
	}
	doc.drawText("F1", 10, doc.marginX, doc.pageH-62, sub)
	doc.y = doc.pageH - 110

	// KPI Strip (4 cards across)
	if len(rep.KPIs) > 0 {
		doc.ensureSpace(72)
		n := len(rep.KPIs)
		if n > 4 {
			n = 4
		}
		cardW := (doc.pageW - 2*doc.marginX - float64(n-1)*8) / float64(n)
		for i := 0; i < n; i++ {
			k := rep.KPIs[i]
			x := doc.marginX + float64(i)*(cardW+8)
			doc.setFillRGB(0.97, 0.97, 0.98)
			doc.setStrokeRGB(0.82, 0.82, 0.85)
			doc.drawRect(x, doc.y-54, cardW, 54, true, true)
			doc.setFillRGB(0.35, 0.35, 0.38)
			doc.drawText("F1", 8.5, x+8, doc.y-15, k.Label)
			doc.setFillRGB(0.07, 0.07, 0.07)
			doc.drawText("F2", 16, x+8, doc.y-35, k.Value)
			if k.Subtext != "" {
				doc.setFillRGB(0.42, 0.42, 0.45)
				subT := k.Subtext
				if len(subT) > 26 {
					subT = subT[:25] + "…"
				}
				doc.drawText("F1", 7.5, x+8, doc.y-48, subT)
			}
		}
		doc.y -= 70
	}

	// Executive Summary
	if len(rep.ExecutiveSummary) > 0 {
		doc.addSectionHeading("Executive Summary", [3]float64{ar, ag, ab})
		doc.setFillRGB(0.12, 0.12, 0.14)
		for _, bullet := range rep.ExecutiveSummary {
			lines := wrapLines("- "+bullet, 86)
			for _, ln := range lines {
				doc.ensureSpace(15)
				doc.drawText("F1", 10, doc.marginX+4, doc.y, ln)
				doc.y -= 14
			}
			doc.y -= 3
		}
	}

	if strings.TrimSpace(rep.Notes) != "" {
		doc.addSectionHeading("Analyst Notes", [3]float64{sr, sg, sb})
		doc.setFillRGB(0.18, 0.18, 0.2)
		for _, ln := range wrapLines(rep.Notes, 88) {
			doc.ensureSpace(14)
			doc.drawText("F1", 9.5, doc.marginX+4, doc.y, ln)
			doc.y -= 13
		}
	}

	// Native Vector Bar Chart
	if len(rep.ChartSeries) > 0 {
		doc.addSectionHeading(rep.ChartTitle, [3]float64{sr, sg, sb})
		maxVal := 0.0
		for _, item := range rep.ChartSeries {
			if item.Value > maxVal {
				maxVal = item.Value
			}
		}
		if maxVal <= 0 {
			maxVal = 1
		}
		barMaxW := doc.pageW - 2*doc.marginX - 180
		for _, item := range rep.ChartSeries {
			doc.ensureSpace(22)
			lbl := item.Label
			if len(lbl) > 22 {
				lbl = lbl[:21] + "…"
			}
			doc.setFillRGB(0.1, 0.1, 0.12)
			doc.drawText("F1", 9.5, doc.marginX, doc.y-10, lbl)
			w := (item.Value / maxVal) * barMaxW
			if w < 2 {
				w = 2
			}
			doc.setFillRGB(pr, pg, pb)
			doc.drawRect(doc.marginX+130, doc.y-13, w, 11, true, false)
			doc.setFillRGB(0.25, 0.25, 0.28)
			doc.drawText("F2", 9, doc.marginX+136+w, doc.y-10, fmt.Sprintf("%.0f", item.Value))
			doc.y -= 20
		}
	}

	// Tables
	for _, tbl := range rep.Tables {
		doc.addSectionHeading(tbl.Title, [3]float64{pr, pg, pb})
		colCount := len(tbl.Headers)
		if colCount == 0 {
			continue
		}
		colW := (doc.pageW - 2*doc.marginX) / float64(colCount)
		doc.ensureSpace(22)
		doc.setFillRGB(pr, pg, pb)
		doc.drawRect(doc.marginX, doc.y-16, doc.pageW-2*doc.marginX, 16, true, false)
		doc.setFillRGB(1, 1, 1)
		for c, h := range tbl.Headers {
			if len(h) > 14 {
				h = h[:13] + "."
			}
			doc.drawText("F2", 8, doc.marginX+float64(c)*colW+4, doc.y-12, h)
		}
		doc.y -= 18

		for rIdx, row := range tbl.Rows {
			doc.ensureSpace(16)
			if rIdx%2 == 1 {
				doc.setFillRGB(0.96, 0.96, 0.97)
				doc.drawRect(doc.marginX, doc.y-14, doc.pageW-2*doc.marginX, 14, true, false)
			}
			doc.setFillRGB(0.1, 0.1, 0.12)
			for c := 0; c < colCount && c < len(row); c++ {
				cellVal := row[c]
				maxLen := int(colW/5.0) + 2
				if maxLen < 8 {
					maxLen = 8
				}
				if len(cellVal) > maxLen {
					cellVal = cellVal[:maxLen-1] + "…"
				}
				doc.drawText("F1", 8, doc.marginX+float64(c)*colW+4, doc.y-10, cellVal)
			}
			doc.y -= 15
		}
	}

	// Evidence Quotes
	if len(rep.Quotes) > 0 {
		doc.addSectionHeading("Audience Evidence Quotes", [3]float64{ar, ag, ab})
		for _, q := range rep.Quotes {
			lines := wrapLines(fmt.Sprintf("%s (%d likes): \"%s\"", q.Author, q.Likes, q.Text), 86)
			doc.ensureSpace(float64(len(lines)*13 + 8))
			doc.setFillRGB(0.15, 0.15, 0.18)
			for _, ln := range lines {
				doc.drawText("F1", 9, doc.marginX+6, doc.y, ln)
				doc.y -= 12.5
			}
			doc.y -= 5
		}
	}

	// Coverage & Methodology
	if len(rep.CoverageMethodology) > 0 {
		doc.addSectionHeading("Data Coverage & Methodology", [3]float64{0.4, 0.4, 0.45})
		doc.setFillRGB(0.35, 0.35, 0.38)
		for _, m := range rep.CoverageMethodology {
			for _, ln := range wrapLines("- "+m, 92) {
				doc.ensureSpace(13)
				doc.drawText("F1", 8.5, doc.marginX+4, doc.y, ln)
				doc.y -= 12
			}
		}
	}

	// Draw consistent footer + page numbers onto every page
	totalPages := len(doc.pages)
	for i := range doc.pages {
		buf := &doc.pages[i]
		fmt.Fprintf(buf, "0.85 0.85 0.88 RG 0.5 w %.2f 42 m %.2f 42 l S\n", doc.marginX, doc.pageW-doc.marginX)
		fmt.Fprintf(buf, "0.45 0.45 0.48 rg BT /F1 8 Tf %.2f 28 Td (%s) Tj ET\n", doc.marginX, pdfEscape(doc.footer))
		fmt.Fprintf(buf, "0.45 0.45 0.48 rg BT /F1 8 Tf %.2f 28 Td (Page %d of %d) Tj ET\n", doc.pageW-doc.marginX-52, i+1, totalPages)
	}

	// Assemble valid PDF 1.4 binary with exact byte-offset xref table
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")

	// Object numbers:
	// 1: Catalog
	// 2: Pages
	// 3: Font F1 (Helvetica)
	// 4: Font F2 (Helvetica-Bold)
	// For each page i (0..N-1):
	//   pageObjID    = 5 + i*2
	//   contentObjID = 6 + i*2
	totalObjs := 4 + totalPages*2
	offsets := make([]int, totalObjs+1)

	writeObj := func(id int, body string) {
		offsets[id] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	kids := make([]string, totalPages)
	for i := 0; i < totalPages; i++ {
		kids[i] = fmt.Sprintf("%d 0 R", 5+i*2)
	}

	writeObj(1, `<< /Type /Catalog /Pages 2 0 R >>`)
	writeObj(2, fmt.Sprintf(`<< /Type /Pages /Kids [ %s ] /Count %d >>`, strings.Join(kids, " "), totalPages))
	writeObj(3, `<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>`)
	writeObj(4, `<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>`)

	for i := 0; i < totalPages; i++ {
		pageObjID := 5 + i*2
		contentObjID := 6 + i*2
		streamBytes := doc.pages[i].Bytes()
		writeObj(pageObjID, fmt.Sprintf(
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>`,
			doc.pageW, doc.pageH, contentObjID,
		))
		offsets[contentObjID] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n<< /Length %d >>\nstream\n", contentObjID, len(streamBytes))
		out.Write(streamBytes)
		out.WriteString("\nendstream\nendobj\n")
	}

	xrefPos := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", totalObjs+1)
	out.WriteString("0000000000 65535 f \n")
	for id := 1; id <= totalObjs; id++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[id])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", totalObjs+1, xrefPos)

	if err := os.WriteFile(outputPath, out.Bytes(), 0o644); err != nil {
		return warnings, err
	}
	return warnings, nil
}
