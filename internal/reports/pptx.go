package reports

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func xmlEsc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func cleanHexColor(hex, fallback string) string {
	h := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(hex), "#"))
	if len(h) != 6 {
		return fallback
	}
	for _, r := range h {
		if !((r >= '0' && r <= '9') || (r >= 'A' && r <= 'F')) {
			return fallback
		}
	}
	return h
}

// RenderPPTX generates a native, 16:9 widescreen, editable OOXML PowerPoint (.pptx) presentation
// with real editable text boxes, native tables, native bar charts, and optional embedded client logo.
func RenderPPTX(rep ReportData, outputPath string) ([]string, error) {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return nil, err
	}

	var warnings []string
	var logoBytes []byte
	var logoExt string
	if strings.TrimSpace(rep.Brand.LogoPath) != "" {
		mime, data, err := ValidateLogoFile(rep.Brand.LogoPath)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Logo skipped in PPTX: %v", err))
		} else if len(data) > 0 {
			logoBytes = data
			if mime == "image/png" {
				logoExt = "png"
			} else {
				logoExt = "jpg"
			}
		}
	}

	primaryHex := cleanHexColor(rep.Brand.PrimaryColor, "111111")
	secondaryHex := cleanHexColor(rep.Brand.SecondaryColor, "F5B700")
	accentHex := cleanHexColor(rep.Brand.AccentColor, "E11D48")

	// Assemble slide XMLs
	var slides []string
	// Slide 1: Title & Brand Cover (with optional logo)
	slides = append(slides, buildTitleSlideXML(rep, primaryHex, secondaryHex, len(logoBytes) > 0))
	// Slide 2: Executive Summary & KPI Cards
	slides = append(slides, buildSummaryKPISlideXML(rep, primaryHex, secondaryHex, accentHex))
	// Slide 3: Visual Bar Chart (if chart data exists)
	if len(rep.ChartSeries) > 0 {
		slides = append(slides, buildBarChartSlideXML(rep, primaryHex, secondaryHex))
	}
	// Slide 4+: Native editable tables
	for _, tbl := range rep.Tables {
		slides = append(slides, buildTableSlideXML(tbl, primaryHex, secondaryHex))
	}
	// Quotes slide
	if len(rep.Quotes) > 0 {
		slides = append(slides, buildQuotesSlideXML(rep, primaryHex, accentHex))
	}
	// Methodology & Coverage slide
	slides = append(slides, buildMethodologySlideXML(rep, primaryHex))

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addFile := func(name string, content []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(content)
		return err
	}

	if err := addFile("[Content_Types].xml", []byte(buildContentTypesXML(len(slides), logoExt))); err != nil {
		return warnings, err
	}
	if err := addFile("_rels/.rels", []byte(rootRelsXML)); err != nil {
		return warnings, err
	}
	if err := addFile("ppt/presentation.xml", []byte(buildPresentationXML(len(slides)))); err != nil {
		return warnings, err
	}
	if err := addFile("ppt/_rels/presentation.xml.rels", []byte(buildPresentationRelsXML(len(slides)))); err != nil {
		return warnings, err
	}
	if err := addFile("ppt/slideMasters/slideMaster1.xml", []byte(slideMasterXML)); err != nil {
		return warnings, err
	}
	if err := addFile("ppt/slideMasters/_rels/slideMaster1.xml.rels", []byte(slideMasterRelsXML)); err != nil {
		return warnings, err
	}
	if err := addFile("ppt/slideLayouts/slideLayout1.xml", []byte(slideLayoutXML)); err != nil {
		return warnings, err
	}
	if err := addFile("ppt/slideLayouts/_rels/slideLayout1.xml.rels", []byte(slideLayoutRelsXML)); err != nil {
		return warnings, err
	}
	if err := addFile("ppt/theme/theme1.xml", []byte(themeXML)); err != nil {
		return warnings, err
	}

	if len(logoBytes) > 0 {
		if err := addFile("ppt/media/logo."+logoExt, logoBytes); err != nil {
			return warnings, err
		}
	}

	for i, sXML := range slides {
		idx := i + 1
		if err := addFile(fmt.Sprintf("ppt/slides/slide%d.xml", idx), []byte(sXML)); err != nil {
			return warnings, err
		}
		includeLogoRel := (idx == 1 && len(logoBytes) > 0)
		if err := addFile(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", idx), []byte(buildSlideRelsXML(includeLogoRel, logoExt))); err != nil {
			return warnings, err
		}
	}

	if err := zw.Close(); err != nil {
		return warnings, err
	}
	if err := os.WriteFile(outputPath, buf.Bytes(), 0o644); err != nil {
		return warnings, err
	}
	return warnings, nil
}

func textBoxShape(id int, name string, x, y, cx, cy int64, bgHex string, paragraphs []string) string {
	fillXML := `<a:noFill/>`
	if bgHex != "" {
		fillXML = fmt.Sprintf(`<a:solidFill><a:srgbClr val="%s"/></a:solidFill>`, bgHex)
	}
	return fmt.Sprintf(`<p:sp>
  <p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>
  <p:spPr>
    <a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>
    <a:prstGeom prst="rect"><a:avLst/></a:prstGeom>
    %s
  </p:spPr>
  <p:txBody>
    <a:bodyPr wrap="square" lIns="91440" tIns="45720" rIns="91440" bIns="45720"/>
    <a:lstStyle/>
    %s
  </p:txBody>
</p:sp>`, id, xmlEsc(name), x, y, cx, cy, fillXML, strings.Join(paragraphs, "\n"))
}

func paraXML(text string, sizePt int, bold bool, colorHex string) string {
	bAttr := ""
	if bold {
		bAttr = ` b="1"`
	}
	return fmt.Sprintf(`<a:p><a:r><a:rPr lang="en-US" sz="%d"%s dirty="0"><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:rPr><a:t>%s</a:t></a:r></a:p>`,
		sizePt*100, bAttr, colorHex, xmlEsc(text))
}

func wrapSlide(spTreeBody string) string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">
  <p:cSld>
    <p:spTree>
      <p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
      <p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>
      ` + spTreeBody + `
    </p:spTree>
  </p:cSld>
  <p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>
</p:sld>`
}

func buildTitleSlideXML(rep ReportData, primaryHex, secondaryHex string, hasLogo bool) string {
	var parts []string
	// Top brand stripe
	parts = append(parts, textBoxShape(2, "BrandBar", 0, 0, 12192000, 1800000, secondaryHex, []string{
		paraXML(rep.WorkspaceName, 14, true, primaryHex),
	}))
	parts = append(parts, textBoxShape(3, "Title", 685800, 2200000, 10800000, 1800000, "", []string{
		paraXML(rep.Title, 34, true, primaryHex),
		paraXML(rep.Subtitle, 16, false, "52525B"),
	}))
	metaLine := fmt.Sprintf("Report Type: %s  |  Metric Version: %s  |  Generated: %s",
		strings.ReplaceAll(rep.ReportType, "_", " "), rep.MetricVersion, rep.GeneratedAt)
	parts = append(parts, textBoxShape(4, "Meta", 685800, 5600000, 10800000, 600000, "", []string{
		paraXML(metaLine, 12, false, "71717A"),
	}))
	if hasLogo {
		parts = append(parts, `<p:pic>
  <p:nvPicPr><p:cNvPr id="5" name="ClientLogo"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr>
  <p:blipFill><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></p:blipFill>
  <p:spPr><a:xfrm><a:off x="9800000" y="240000"/><a:ext cx="1800000" cy="1200000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr>
</p:pic>`)
	}
	return wrapSlide(strings.Join(parts, "\n"))
}

func buildSummaryKPISlideXML(rep ReportData, primaryHex, secondaryHex, accentHex string) string {
	var parts []string
	parts = append(parts, textBoxShape(2, "Heading", 600000, 350000, 11000000, 550000, "", []string{
		paraXML("Executive Summary & Key Metrics", 24, true, primaryHex),
	}))
	id := 3
	n := len(rep.KPIs)
	if n > 4 {
		n = 4
	}
	for i := 0; i < n; i++ {
		k := rep.KPIs[i]
		x := int64(600000 + i*2750000)
		parts = append(parts, textBoxShape(id, "KPI_"+k.Label, x, 1050000, 2600000, 1250000, "F4F4F5", []string{
			paraXML(k.Label, 11, true, "52525B"),
			paraXML(k.Value, 24, true, primaryHex),
			paraXML(k.Subtext, 9, false, "71717A"),
		}))
		id++
	}
	var bullets []string
	for _, b := range rep.ExecutiveSummary {
		bullets = append(bullets, paraXML("• "+b, 14, false, "18181B"))
	}
	if strings.TrimSpace(rep.Notes) != "" {
		bullets = append(bullets, paraXML("Notes: "+rep.Notes, 12, false, accentHex))
	}
	parts = append(parts, textBoxShape(id, "ExecSummary", 600000, 2600000, 11000000, 3800000, "", bullets))
	_ = secondaryHex
	return wrapSlide(strings.Join(parts, "\n"))
}

func buildBarChartSlideXML(rep ReportData, primaryHex, secondaryHex string) string {
	var parts []string
	parts = append(parts, textBoxShape(2, "ChartTitle", 600000, 350000, 11000000, 550000, "", []string{
		paraXML(rep.ChartTitle, 24, true, primaryHex),
	}))
	maxV := 0.0
	for _, it := range rep.ChartSeries {
		if it.Value > maxV {
			maxV = it.Value
		}
	}
	if maxV <= 0 {
		maxV = 1
	}
	id := 3
	limit := len(rep.ChartSeries)
	if limit > 8 {
		limit = 8
	}
	for i := 0; i < limit; i++ {
		it := rep.ChartSeries[i]
		y := int64(1150000 + i*620000)
		parts = append(parts, textBoxShape(id, "Label", 600000, y, 2800000, 460000, "", []string{
			paraXML(it.Label, 13, true, primaryHex),
		}))
		id++
		barW := int64((it.Value / maxV) * 6800000)
		if barW < 180000 {
			barW = 180000
		}
		parts = append(parts, textBoxShape(id, "Bar", 3500000, y+40000, barW, 380000, secondaryHex, []string{
			paraXML(fmt.Sprintf("%.0f", it.Value), 12, true, primaryHex),
		}))
		id++
	}
	return wrapSlide(strings.Join(parts, "\n"))
}

func buildTableSlideXML(tbl ReportTable, primaryHex, secondaryHex string) string {
	var parts []string
	parts = append(parts, textBoxShape(2, "TableTitle", 600000, 350000, 11000000, 550000, "", []string{
		paraXML(tbl.Title, 22, true, primaryHex),
	}))

	colN := len(tbl.Headers)
	if colN == 0 {
		return wrapSlide(strings.Join(parts, "\n"))
	}
	totalW := int64(11000000)
	colW := totalW / int64(colN)

	var gridCols strings.Builder
	for i := 0; i < colN; i++ {
		fmt.Fprintf(&gridCols, `<a:gridCol w="%d"/>`, colW)
	}
	var rowsXML strings.Builder
	// Header row
	rowsXML.WriteString(`<a:tr h="420000">`)
	for _, h := range tbl.Headers {
		fmt.Fprintf(&rowsXML, `<a:tc><a:txBody><a:bodyPr/><a:lstStyle/>%s</a:txBody><a:tcPr><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:tcPr></a:tc>`,
			paraXML(h, 11, true, "FFFFFF"), primaryHex)
	}
	rowsXML.WriteString(`</a:tr>`)

	maxRows := len(tbl.Rows)
	if maxRows > 10 {
		maxRows = 10
	}
	for r := 0; r < maxRows; r++ {
		bg := "FFFFFF"
		if r%2 == 1 {
			bg = "F4F4F5"
		}
		rowsXML.WriteString(`<a:tr h="380000">`)
		for c := 0; c < colN; c++ {
			val := ""
			if c < len(tbl.Rows[r]) {
				val = tbl.Rows[r][c]
			}
			fmt.Fprintf(&rowsXML, `<a:tc><a:txBody><a:bodyPr/><a:lstStyle/>%s</a:txBody><a:tcPr><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:tcPr></a:tc>`,
				paraXML(val, 10, false, "18181B"), bg)
		}
		rowsXML.WriteString(`</a:tr>`)
	}
	_ = secondaryHex

	tableFrame := fmt.Sprintf(`<p:graphicFrame>
  <p:nvGraphicFramePr><p:cNvPr id="3" name="DataTable"/><p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr><p:nvPr/></p:nvGraphicFramePr>
  <p:xfrm><a:off x="600000" y="1050000"/><a:ext cx="%d" cy="5200000"/></p:xfrm>
  <a:graphic>
    <a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table">
      <a:tbl>
        <a:tblPr firstRow="1" bandRow="1"/>
        <a:tblGrid>%s</a:tblGrid>
        %s
      </a:tbl>
    </a:graphicData>
  </a:graphic>
</p:graphicFrame>`, totalW, gridCols.String(), rowsXML.String())
	parts = append(parts, tableFrame)
	return wrapSlide(strings.Join(parts, "\n"))
}

func buildQuotesSlideXML(rep ReportData, primaryHex, accentHex string) string {
	var parts []string
	parts = append(parts, textBoxShape(2, "QuotesTitle", 600000, 350000, 11000000, 550000, "", []string{
		paraXML("Audience Evidence Quotes", 22, true, primaryHex),
	}))
	var lines []string
	for i, q := range rep.Quotes {
		if i >= 6 {
			break
		}
		lines = append(lines, paraXML(fmt.Sprintf("%s (%d likes): \"%s\"", q.Author, q.Likes, q.Text), 13, false, "18181B"))
	}
	parts = append(parts, textBoxShape(3, "QuotesBody", 600000, 1050000, 11000000, 5200000, "FAFAFA", lines))
	_ = accentHex
	return wrapSlide(strings.Join(parts, "\n"))
}

func buildMethodologySlideXML(rep ReportData, primaryHex string) string {
	var parts []string
	parts = append(parts, textBoxShape(2, "MethodTitle", 600000, 350000, 11000000, 550000, "", []string{
		paraXML("Data Coverage & Methodology", 22, true, primaryHex),
	}))
	var lines []string
	for _, m := range rep.CoverageMethodology {
		lines = append(lines, paraXML("• "+m, 13, false, "3F3F46"))
	}
	parts = append(parts, textBoxShape(3, "MethodBody", 600000, 1050000, 11000000, 5000000, "", lines))
	return wrapSlide(strings.Join(parts, "\n"))
}

func buildContentTypesXML(slideCount int, logoExt string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>`)
	if logoExt == "png" {
		b.WriteString(`<Default Extension="png" ContentType="image/png"/>`)
	} else if logoExt == "jpg" {
		b.WriteString(`<Default Extension="jpg" ContentType="image/jpeg"/>`)
	}
	b.WriteString(`
  <Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>
  <Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/>
  <Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>
  <Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`)
	for i := 1; i <= slideCount; i++ {
		fmt.Fprintf(&b, `<Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`, i)
	}
	b.WriteString(`</Types>`)
	return b.String()
}

func buildPresentationXML(slideCount int) string {
	var ids strings.Builder
	for i := 1; i <= slideCount; i++ {
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="rId%d"/>`, 255+i, i+1)
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:presentation xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">
  <p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>
  <p:sldIdLst>%s</p:sldIdLst>
  <p:sldSz cx="12192000" cy="6858000"/>
  <p:notesSz cx="6858000" cy="9144000"/>
</p:presentation>`, ids.String())
}

func buildPresentationRelsXML(slideCount int) string {
	var rels strings.Builder
	rels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>`)
	for i := 1; i <= slideCount; i++ {
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`, i+1, i)
	}
	rels.WriteString(`</Relationships>`)
	return rels.String()
}

func buildSlideRelsXML(includeLogo bool, logoExt string) string {
	extra := ""
	if includeLogo && logoExt != "" {
		extra = fmt.Sprintf(`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/logo.%s"/>`, logoExt)
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>` + extra + `</Relationships>`
}

const rootRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
</Relationships>`

const slideMasterXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sldMaster xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">
  <p:cSld><p:bg><p:bgPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill><a:effectLst/></p:bgPr></p:bg><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld>
  <p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>
  <p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>
</p:sldMaster>`

const slideMasterRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="../theme/theme1.xml"/>
</Relationships>`

const slideLayoutXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" type="blank">
  <p:cSld name="Blank"><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld>
  <p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>
</p:sldLayout>`

const slideLayoutRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/>
</Relationships>`

const themeXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="ToolkitTheme">
  <a:themeElements>
    <a:clrScheme name="Toolkit">
      <a:dk1><a:srgbClr val="111111"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>
      <a:dk2><a:srgbClr val="27272A"/></a:dk2><a:lt2><a:srgbClr val="F4F4F5"/></a:lt2>
      <a:accent1><a:srgbClr val="F5B700"/></a:accent1><a:accent2><a:srgbClr val="E11D48"/></a:accent2>
      <a:accent3><a:srgbClr val="059669"/></a:accent3><a:accent4><a:srgbClr val="2563EB"/></a:accent4>
      <a:accent5><a:srgbClr val="7C3AED"/></a:accent5><a:accent6><a:srgbClr val="D97706"/></a:accent6>
      <a:hlink><a:srgbClr val="2563EB"/></a:hlink><a:folHlink><a:srgbClr val="7C3AED"/></a:folHlink>
    </a:clrScheme>
    <a:fontScheme name="ToolkitFonts">
      <a:majorFont><a:latin typeface="Helvetica"/></a:majorFont>
      <a:minorFont><a:latin typeface="Helvetica"/></a:minorFont>
    </a:fontScheme>
    <a:fmtScheme name="ToolkitFmt"><a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:fillStyleLst><a:lnStyleLst><a:ln w="9525"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln></a:lnStyleLst><a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst><a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:bgFillStyleLst></a:fmtScheme>
  </a:themeElements>
</a:theme>`
