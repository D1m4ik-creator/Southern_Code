// Package report renders portable engineering reports without external programs.
package report

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"unicode"

	"github.com/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

// Section is a heading and its plain-text body. Newlines are preserved.
type Section struct {
	Heading string
	Text    string
}

// Render creates a DOCX or PDF document. Fonts for PDF are embedded in the binary.
func Render(format string, title string, sections []Section) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "docx":
		return renderDOCX(title, sections)
	case "pdf":
		return renderPDF(title, sections)
	default:
		return nil, fmt.Errorf("unsupported report format %q", format)
	}
}

func clean(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF) {
			return r
		}
		return -1
	}, s)
}

func xmlText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(clean(s)))
	return b.String()
}

func paragraph(style, text string) string {
	var b strings.Builder
	b.WriteString(`<w:p><w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`)
	for i, line := range strings.Split(clean(text), "\n") {
		if i > 0 {
			b.WriteString(`<w:r><w:br/></w:r>`)
		}
		// Tabs must be OOXML elements rather than literal XML whitespace.
		for j, part := range strings.Split(line, "\t") {
			if j > 0 {
				b.WriteString(`<w:r><w:tab/></w:r>`)
			}
			b.WriteString(`<w:r><w:t xml:space="preserve">` + xmlText(part) + `</w:t></w:r>`)
		}
	}
	b.WriteString(`</w:p>`)
	return b.String()
}

func renderDOCX(title string, sections []Section) ([]byte, error) {
	var body strings.Builder
	body.WriteString(paragraph("Title", title))
	for _, s := range sections {
		if s.Heading != "" {
			body.WriteString(paragraph("Heading1", s.Heading))
		}
		// Separate paragraphs let Word paginate arbitrarily long section bodies.
		for _, line := range strings.Split(clean(s.Text), "\n") {
			body.WriteString(paragraph("Normal", line))
		}
	}
	files := []struct{ name, text string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/_rels/document.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`},
		{"word/styles.xml", `<?xml version="1.0" encoding="UTF-8"?><w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:cs="Arial"/><w:sz w:val="22"/><w:lang w:val="ru-RU"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="120" w:line="276" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults><w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style><w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:basedOn w:val="Normal"/><w:pPr><w:spacing w:after="280"/><w:keepNext/></w:pPr><w:rPr><w:b/><w:color w:val="193A5A"/><w:sz w:val="36"/></w:rPr></w:style><w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:pPr><w:keepNext/><w:spacing w:before="240" w:after="120"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:color w:val="193A5A"/><w:sz w:val="28"/></w:rPr></w:style></w:styles>`},
		{"word/document.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body.String() + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134"/></w:sectPr></w:body></w:document>`},
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, file := range files {
		w, err := z.Create(file.name)
		if err != nil {
			return nil, err
		}
		if _, err = w.Write([]byte(file.text)); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func renderPDF(title string, sections []Section) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetMargins(20, 20, 20)
	p.SetAutoPageBreak(true, 20)
	p.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	p.AddUTF8FontFromBytes("Go", "B", gobold.TTF)
	p.SetTitle(clean(title), true)
	p.SetAuthor("ТехНаставник AI", true)
	p.AddPage()
	write := func(text, style string, size, height float64) {
		p.SetFont("Go", style, size)
		// fpdf embeds BMP characters; replace supplementary characters explicitly.
		text = strings.Map(func(r rune) rune {
			if r > 0xFFFF {
				return unicode.ReplacementChar
			}
			return r
		}, clean(text))
		text = strings.ReplaceAll(text, "\t", "    ")
		for _, line := range strings.Split(text, "\n") {
			if line == "" {
				p.Ln(height)
				continue
			}
			p.MultiCell(0, height, line, "", "L", false)
		}
	}
	p.SetTextColor(25, 58, 90)
	write(title, "B", 19, 9)
	p.Ln(4)
	for _, s := range sections {
		if s.Heading != "" {
			if p.GetY() > 252 {
				p.AddPage()
			}
			p.SetTextColor(25, 58, 90)
			write(s.Heading, "B", 14, 7)
			p.Ln(2)
		}
		p.SetTextColor(30, 30, 30)
		write(s.Text, "", 11, 5.5)
		p.Ln(4)
	}
	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, fmt.Errorf("render PDF: %w", err)
	}
	return out.Bytes(), nil
}
