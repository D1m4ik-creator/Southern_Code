package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDemo(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats().Tools != 2 || c.Stats().EquipmentPages != 1 {
		t.Fatal(c.Stats())
	}
	hits := c.Search("tools", "  m10   метчик  ", 10)
	if len(hits) != 1 || *hits[0].Quantity != 6 || !strings.Contains(hits[0].Source, "1230") {
		t.Fatal(hits)
	}
	checkSolex(t, c)
	for _, kind := range []string{"tools", "equipment", "bad"} {
		if len(c.Search(kind, "", 5)) != 0 || len(c.Search(kind, "x", 0)) != 0 || len(c.Search(kind, "x", -1)) != 0 {
			t.Fatal("invalid query returned results")
		}
	}
	b, err := json.Marshal(c.Stats())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"equipment_pages"`) || !strings.Contains(string(b), `"tools_source"`) {
		t.Fatal(string(b))
	}
	b, err = json.Marshal(c.Search("equipment", "NL635ZF", 1)[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "quantity") {
		t.Fatal(string(b))
	}
}

func checkSolex(t *testing.T, c *Catalog) {
	t.Helper()
	h := c.Search("equipment", "nl635zf", 10)
	if len(h) != 1 || !strings.Contains(h[0].Source, "11") {
		t.Fatalf("SOLEX hits: %+v", h)
	}
	compact := strings.ReplaceAll(h[0].Text, " ", "")
	if !strings.Contains(compact, "15мм") || !strings.Contains(compact, "1500мм") {
		t.Fatalf("missing length disagreement: %s", h[0].Text)
	}
}

func TestLocalAndIndependentFallback(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(dir)
	if err != nil || c.Stats().Tools != 2 {
		t.Fatalf("%v %v", c, err)
	}
	writeFixture(t, dir, "tools.txt", "\ufeff1: A1='Heading'\r\n10: A10='МЕТЧИК  М10 HSSE, шт' | B10=3.5\r\n11: A11=\"Сверло M8 1'', шт\" | B11=0\n12: A12='Итог' | B12=3.5\n")
	c, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats().Tools != 2 || !strings.HasPrefix(c.Stats().ToolsSource, "local:") || !strings.HasPrefix(c.Stats().EquipmentSource, "demo:") {
		t.Fatal(c.Stats())
	}
	h := c.Search("tools", "hsse M10", 1)
	if len(h) != 1 || *h[0].Quantity != 3.5 || !strings.Contains(h[0].Source, "A10:B10") {
		t.Fatal(h)
	}
	if len(c.Search("tools", "M10 сверло", 10)) != 0 {
		t.Fatal("terms must all match")
	}
	if hits := c.Search("tools", "сверло 1''", 10); len(hits) != 1 || *hits[0].Quantity != 0 {
		t.Fatal(hits)
	}
	writeFixture(t, dir, "equipment.txt", "\nPAGE 4\nСтанок\nABC\nДлина 600 мм\nPAGE 11\nSOLEX NL635ZF 15 мм; SOLEX NL635ZF 1500 мм\n")
	c, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats().EquipmentPages != 2 || len(c.Search("equipment", "abc 600", 1)) != 1 {
		t.Fatal(c.Stats())
	}
	checkSolex(t, c)
}

func TestBadExistingFiles(t *testing.T) {
	for _, fixture := range []struct{ name, content string }{
		{"tools.txt", ""}, {"tools.txt", "bad"},
		{"tools.txt", "10: A10='x' | B10=NaN"},
		{"tools.txt", "10: A10='x' | B10=-1"},
		{"tools.txt", "10: A10='x' | B11=1"},
		{"tools.txt", "10: A10='x' | B10=1\n10: A10='x' | B10=2"},
		{"tools.txt", string([]byte{0xff})},
		{"equipment.txt", ""}, {"equipment.txt", "some text"},
		{"equipment.txt", "PAGE 0\nx"}, {"equipment.txt", "PAGE 1"},
		{"equipment.txt", "PAGE 1\nx\nPAGE 1\ny"},
	} {
		t.Run(fixture.name+fixture.content, func(t *testing.T) {
			dir := t.TempDir()
			writeFixture(t, dir, fixture.name, fixture.content)
			if _, err := Load(dir); err == nil {
				t.Fatal("expected error")
			}
		})
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "tools.txt"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("directory must not silently fall back")
	}
}

// Set these only for a local verification run. No original data or absolute
// machine paths are embedded in this package or its fixtures.
func TestRealSourceFiles(t *testing.T) {
	tools, equipment := os.Getenv("CATALOG_TEST_TOOLS"), os.Getenv("CATALOG_TEST_EQUIPMENT")
	if tools == "" || equipment == "" {
		t.Skip("optional local source verification")
	}
	dir := t.TempDir()
	for name, path := range map[string]string{"tools.txt": tools, "equipment.txt": equipment} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, dir, name, string(data))
	}
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats().Tools != 5187 || c.Stats().EquipmentPages != 17 {
		t.Fatal(c.Stats())
	}
	if len(c.Search("tools", "метчик M10", 100)) == 0 {
		t.Fatal("no M10 taps")
	}
	checkSolex(t, c)
	t.Logf("verified local sources: %+v", c.Stats())
}

func TestOptionalMaterialSearch(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats().HandbookPages != 0 || c.Stats().CapabilityLines != 0 || len(c.Search("handbook", "сталь", 10)) != 0 || len(c.Search("capabilities", "сталь", 10)) != 0 {
		t.Fatal("optional sources must not use demo")
	}
	writeFixture(t, dir, "handbook.txt", "\fСТАЛЬ\nОбработка резанием HSSE М10\f\fПоследняя страница\f")
	writeFixture(t, dir, "capabilities.txt", "\nТОКАРНЫЙ участок\r\n\nОбработка M10 на SOLEX\n")
	c, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats().HandbookPages != 5 || c.Stats().CapabilityLines != 4 {
		t.Fatal(c.Stats())
	}
	h := c.Search("handbook", "  m10   СТАЛЬ hsse ", 10)
	if len(h) != 1 || !strings.Contains(h[0].Source, "стр. 2") || h[0].Quantity != nil {
		t.Fatal(h)
	}
	h = c.Search("handbook", "последняя", 10)
	if len(h) != 1 || !strings.Contains(h[0].Source, "стр. 4") {
		t.Fatal(h)
	}
	h = c.Search("capabilities", "обработка м10", 10)
	if len(h) != 1 || !strings.Contains(h[0].Source, "строка 4") {
		t.Fatal(h)
	}
	if len(c.Search("handbook", "сталь последняя", 10)) != 0 {
		t.Fatal("terms must occur in the same returned excerpt")
	}
	b, err := json.Marshal(c.Stats())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"handbook_pages":5`) || !strings.Contains(string(b), `"capability_lines":4`) {
		t.Fatal(string(b))
	}
}

func TestOptionalLongSnippetsAndBounds(t *testing.T) {
	dir := t.TempDir()
	// A match deep in a long page/line must be visible in the returned snippet.
	text := strings.Repeat("начало ", 400) + "ИСКОМЫЙ M10 HSSE " + strings.Repeat("конец ", 400)
	writeFixture(t, dir, "handbook.txt", text)
	writeFixture(t, dir, "capabilities.txt", text)
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"handbook", "capabilities"} {
		h := c.Search(kind, "искомый М10", 100)
		if len(h) != 1 || !matches(h[0].Text, strings.Fields(normalize("искомый М10"))) || len([]rune(h[0].Text)) > snippetRunes+2 {
			t.Fatalf("%s: %+v", kind, h)
		}
	}
	if len(c.Search("handbook", strings.Repeat("x", 4097), 10)) != 0 || len(c.Search("handbook", strings.Repeat("x ", 33), 10)) != 0 {
		t.Fatal("query bound not enforced")
	}
	writeFixture(t, dir, "capabilities.txt", strings.Repeat("x", maxLineBytes+1))
	if _, err = Load(dir); err == nil {
		t.Fatal("oversized line must fail")
	}
	for _, name := range []string{"handbook.txt", "capabilities.txt"} {
		dir := t.TempDir()
		writeFixture(t, dir, name, string([]byte{0xff}))
		if _, err := Load(dir); err == nil {
			t.Fatal("invalid UTF-8 must fail")
		}
	}
}

func TestBlankHandbookPages(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "handbook.txt", "\f\f")
	writeFixture(t, dir, "capabilities.txt", "")
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats().HandbookPages != 3 || c.Stats().CapabilityLines != 0 {
		t.Fatal(c.Stats())
	}
	if len(c.Search("handbook", "anything", 1)) != 0 {
		t.Fatal("blank pages should not produce hits")
	}
}

func TestFileSizeLimit(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "handbook.txt"))
	if err != nil {
		t.Fatal(err)
	}
	err = f.Truncate(maxFileBytes + 1)
	closeErr := f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if _, err = Load(dir); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected bounded read error: %v", err)
	}
}
