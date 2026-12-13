package report

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestDOCXPreservesCyrillicAndValidXML(t *testing.T) {
	data, err := Render("docx", "Отчёт по детали <Вал 2>", []Section{{Heading: "Проверка размеров", Text: "Диаметр 20 ± 0,1 мм & допуск\nНовая строка\tполе\x00"}})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		d := xml.NewDecoder(bytes.NewReader(b))
		for {
			_, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("invalid %s: %v", f.Name, err)
			}
		}
		files[f.Name] = string(b)
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "word/_rels/document.xml.rels", "word/document.xml", "word/styles.xml"} {
		if files[name] == "" {
			t.Fatalf("missing %s", name)
		}
	}
	for _, text := range []string{"Отчёт по детали &lt;Вал 2&gt;", "Диаметр 20 ± 0,1 мм &amp; допуск", "Новая строка", "<w:tab/>"} {
		if !strings.Contains(files["word/document.xml"], text) {
			t.Fatalf("missing %q", text)
		}
	}
}

func TestPDFEmbedsCyrillicAndPaginates(t *testing.T) {
	data, err := Render("pdf", "Отчёт Вал 2", []Section{{Heading: "Проверка", Text: strings.Repeat("Кириллица: Ёжик, диаметр 20 ± 0,1 мм. ", 1000) + "\n" + strings.Repeat("Д", 1000)}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.Contains(data, []byte("%%EOF")) {
		t.Fatal("invalid PDF envelope")
	}
	if bytes.Count(data, []byte("/Type /Page\n")) < 2 {
		t.Fatal("long report must span multiple pages")
	}
	if !bytes.Contains(data, []byte("/FontFile2")) || !bytes.Contains(data, []byte("/ToUnicode")) {
		t.Fatal("embedded font and unicode map required")
	}
	var streams bytes.Buffer
	rest := data
	for {
		start := bytes.Index(rest, []byte("stream\n"))
		if start < 0 {
			break
		}
		rest = rest[start+7:]
		end := bytes.Index(rest, []byte("endstream"))
		if end < 0 {
			break
		}
		r, err := zlib.NewReader(bytes.NewReader(rest[:end]))
		if err == nil {
			io.Copy(&streams, r)
			r.Close()
		}
		rest = rest[end+9:]
	}
	// Verify actual Cyrillic glyphs are mapped back to their Unicode code points.
	if !bytes.Contains(streams.Bytes(), []byte{0x04, 0x01}) || !bytes.Contains(data, []byte("<0000> <FFFF> <0000>")) {
		t.Fatal("Cyrillic Yo or identity Unicode mapping missing")
	}
}

func TestUnsupportedFormat(t *testing.T) {
	if _, err := Render("exe", "", nil); err == nil {
		t.Fatal("unsupported format accepted")
	}
}
func TestEmptyDocuments(t *testing.T) {
	for _, format := range []string{"docx", "pdf"} {
		if _, err := Render(format, "", nil); err != nil {
			t.Fatalf("%s: %v", format, err)
		}
	}
}
