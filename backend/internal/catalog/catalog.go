// Package catalog searches local text extractions. It never uses the network.
package catalog

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Stats struct {
	Tools           int    `json:"tools"`
	EquipmentPages  int    `json:"equipment_pages"`
	ToolsSource     string `json:"tools_source"`
	EquipmentSource string `json:"equipment_source"`
	HandbookPages   int    `json:"handbook_pages"`
	CapabilityLines int    `json:"capability_lines"`
}

type Hit struct {
	Kind     string   `json:"kind"`
	Text     string   `json:"text"`
	Source   string   `json:"source"`
	Quantity *float64 `json:"quantity,omitempty"`
}

type page struct {
	number int
	lines  []string
}
type Catalog struct {
	tools        []Hit
	pages        []page
	stats        Stats
	toolNorm     []string
	handbook     []excerpt
	capabilities []excerpt
}

const maxFileBytes = 32 << 20
const maxLineBytes = 256 << 10
const maxEntries = 200000
const snippetRunes = 1200

type excerpt struct{ text, normalized, source string }

func readLocal(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > maxFileBytes {
		return nil, fmt.Errorf("file exceeds %d bytes", maxFileBytes)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileBytes {
		return nil, fmt.Errorf("file exceeds %d bytes", maxFileBytes)
	}
	return data, nil
}

// Load independently falls back to explicitly labeled demo data for missing files.
// An existing but unreadable or malformed file is an error, never a demo fallback.
func Load(dir string) (*Catalog, error) {
	c := demo()
	if dir == "" {
		return c, nil
	}
	for _, kind := range []string{"tools", "equipment", "handbook", "capabilities"} {
		data, err := readLocal(filepath.Join(dir, kind+".txt"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s.txt: %w", kind, err)
		}
		if !utf8.Valid(data) {
			return nil, fmt.Errorf("%s.txt: expected UTF-8", kind)
		}
		input := strings.TrimPrefix(string(data), "\ufeff")
		switch kind {
		case "tools":
			c.tools, err = parseTools(input)
			c.stats.ToolsSource = "local: tools.txt (Лист1_cells.txt)"
		case "equipment":
			c.pages, err = parseEquipment(input)
			c.stats.EquipmentSource = "local: equipment.txt (Оборудование предприятия.txt)"
		case "handbook":
			c.handbook, c.stats.HandbookPages, err = parseHandbook(input)
		case "capabilities":
			c.capabilities, c.stats.CapabilityLines, err = parseCapabilities(input)
		}
		if err != nil {
			return nil, fmt.Errorf("%s.txt: %w", kind, err)
		}
	}
	c.stats.Tools, c.stats.EquipmentPages = len(c.tools), len(c.pages)
	c.indexTools()
	return c, nil
}

func (c *Catalog) Stats() Stats { return c.stats }

var toolRow = regexp.MustCompile(`^([0-9]+): A([0-9]+)=([\x22\x27].*[\x22\x27]) \| B([0-9]+)=([^ ]+)\s*$`)
var rowPrefix = regexp.MustCompile(`^([0-9]+): A([0-9]+)=`)
var pageHeader = regexp.MustCompile(`^PAGE ([0-9]+)$`)
var extractionEscapes = strings.NewReplacer(`\n`, " ", `\r`, " ", `\t`, " ", `\'`, "'", `\"`, `"`)
var searchLetters = strings.NewReplacer("м", "m", "х", "x", "а", "a", "в", "b", "с", "c", "е", "e", "н", "h", "к", "k", "о", "o", "р", "p", "т", "t", "у", "y", "ё", "e")

func parseTools(input string) ([]Hit, error) {
	var hits []Hit
	seen := map[int]bool{}
	for i, line := range strings.Split(input, "\n") {
		if i >= maxEntries || len(line) > maxLineBytes {
			return nil, fmt.Errorf("too many lines or line %d exceeds limit", i+1)
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		prefix := rowPrefix.FindStringSubmatch(line)
		if prefix == nil {
			return nil, fmt.Errorf("line %d: invalid spreadsheet extraction", i+1)
		}
		row, err := strconv.Atoi(prefix[1])
		if err != nil || prefix[1] != prefix[2] {
			return nil, fmt.Errorf("line %d: invalid row number", i+1)
		}
		if row < 10 {
			continue
		} // report metadata and warehouse subtotal
		m := toolRow.FindStringSubmatch(line)
		if m == nil || m[1] != m[2] || m[1] != m[4] {
			return nil, fmt.Errorf("line %d: invalid tool row", i+1)
		}
		quoted := m[3]
		if quoted[0] != quoted[len(quoted)-1] {
			return nil, fmt.Errorf("line %d: inconsistent quotes", i+1)
		}
		name := quoted[1 : len(quoted)-1]
		name = extractionEscapes.Replace(name)
		if utf8.RuneCountInString(name) > 4096 {
			return nil, fmt.Errorf("line %d: tool name too long", i+1)
		}
		if strings.EqualFold(strings.TrimSpace(name), "Итог") {
			continue
		}
		q, err := strconv.ParseFloat(strings.ReplaceAll(m[5], ",", "."), 64)
		if err != nil || math.IsNaN(q) || math.IsInf(q, 0) || q < 0 || strings.TrimSpace(name) == "" || seen[row] {
			return nil, fmt.Errorf("line %d: invalid or duplicate tool entry", i+1)
		}
		seen[row] = true
		hits = append(hits, Hit{Kind: "tools", Text: strings.Join(strings.Fields(name), " "), Source: fmt.Sprintf("Лист1_cells.txt, строка %d; Лист1!A%d:B%d (local: tools.txt)", row, row, row), Quantity: &q})
	}
	if len(hits) == 0 {
		return nil, fmt.Errorf("no tool entries")
	}
	return hits, nil
}

func parseEquipment(input string) ([]page, error) {
	var pages []page
	seen := map[int]bool{}
	for i, line := range strings.Split(input, "\n") {
		if i >= maxEntries || len(line) > maxLineBytes {
			return nil, fmt.Errorf("too many lines or line %d exceeds limit", i+1)
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if m := pageHeader.FindStringSubmatch(line); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil || n < 1 || seen[n] {
				return nil, fmt.Errorf("line %d: invalid or duplicate page", i+1)
			}
			seen[n] = true
			pages = append(pages, page{number: n})
		} else {
			if len(pages) == 0 || strings.HasPrefix(line, "PAGE ") {
				return nil, fmt.Errorf("line %d: expected PAGE number", i+1)
			}
			pages[len(pages)-1].lines = append(pages[len(pages)-1].lines, line)
		}
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no equipment pages")
	}
	for _, p := range pages {
		if len(p.lines) == 0 {
			return nil, fmt.Errorf("page %d: empty page", p.number)
		}
	}
	return pages, nil
}

// normalize makes common mixed-script engineering identifiers (М10/M10,
// НSS/HSS, х/x) searchable, while retaining the original text in results.
func normalize(s string) string {
	s = strings.ToLower(s)
	s = searchLetters.Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func matches(text string, terms []string) bool {
	return matchesNormalized(normalize(text), terms)
}

func matchesNormalized(n string, terms []string) bool {
	for _, term := range terms {
		if !strings.Contains(n, term) {
			return false
		}
	}
	return true
}

// Search requires all whitespace-separated query terms. Results retain source
// order, and equipment excerpts contain at most 1200 runes. Empty queries and
// nonpositive limits return no results. Limits above 100 are capped.
func (c *Catalog) Search(kind, query string, limit int) []Hit {
	result := []Hit{}
	if len(query) > 4096 {
		return result
	}
	terms := strings.Fields(normalize(query))
	if len(terms) == 0 || len(terms) > 32 || limit <= 0 {
		return result
	}
	if limit > 100 {
		limit = 100
	}
	if kind == "tools" {
		for i, h := range c.tools {
			if matchesNormalized(c.toolNorm[i], terms) {
				result = append(result, h)
				if len(result) == limit {
					break
				}
			}
		}
	} else if kind == "handbook" || kind == "capabilities" {
		docs := c.handbook
		if kind == "capabilities" {
			docs = c.capabilities
		}
		lastSource := ""
		for _, doc := range docs {
			if doc.source == lastSource || !matchesNormalized(doc.normalized, terms) {
				continue
			}
			result = append(result, Hit{Kind: kind, Text: doc.text, Source: doc.source})
			lastSource = doc.source
			if len(result) == limit {
				break
			}
		}
	} else if kind == "equipment" {
		for _, p := range c.pages {
			full := strings.Join(p.lines, " ")
			if !matches(full, terms) {
				continue
			}
			// Use overlapping windows so a table row split across extracted lines
			// is retained, including the two adjacent SOLEX records on page 11.
			runes := []rune(full)
			bestText := ""
			bestScore := -1
			for start := 0; start < len(runes); start += 600 {
				end := start + 1200
				if end > len(runes) {
					end = len(runes)
				}
				text := string(runes[start:end])
				if matches(text, terms) {
					score := 0
					for _, term := range terms {
						score += strings.Count(normalize(text), term)
					}
					if start > 0 {
						text = "…" + text
					}
					if end < len(runes) {
						text += "…"
					}
					if score > bestScore {
						bestScore = score
						bestText = text
					}
				}
				if end == len(runes) {
					break
				}
			}
			if bestText != "" {
				source := fmt.Sprintf("Оборудование предприятия.pdf, стр. %d (local: equipment.txt)", p.number)
				if strings.HasPrefix(c.stats.EquipmentSource, "demo:") {
					source = fmt.Sprintf("ДЕМО: краткий отрывок; Оборудование предприятия.pdf, стр. %d", p.number)
				}
				result = append(result, Hit{Kind: "equipment", Text: bestText, Source: source})
			}
			if len(result) == limit {
				break
			}
		}
	}
	return result
}

func demo() *Catalog {
	q1, q2 := 6.0, 2.0
	c := &Catalog{
		tools: []Hit{
			{Kind: "tools", Text: "МЕТЧИК 2050 М10 глух. HSSE 6Н, шт", Quantity: &q1, Source: "ДЕМО: Лист1_cells.txt, строка 1230; Лист1!A1230:B1230"},
			{Kind: "tools", Text: "АДАПТЕР NK218.32.04, шт", Quantity: &q2, Source: "ДЕМО: Лист1_cells.txt, строка 11; Лист1!A11:B11"},
		},
		pages: []page{{number: 11, lines: []string{
			"Позиция 52. Токарный обрабатывающий центр с ЧПУ SOLEX NL635ZF. Макс. диаметр обработки 630 мм. Макс. длина обработки — 15 мм.",
			"Позиция 53. SOLEX NL635ZF. Макс. диаметр обработки 630 мм. Макс. длина обработки — 1500 мм. Расхождение 15/1500 мм требует подтверждения технологом.",
		}}},
	}
	c.stats = Stats{Tools: len(c.tools), EquipmentPages: len(c.pages), ToolsSource: "demo: 2 примера из Лист1_cells.txt", EquipmentSource: "demo: 2 строки со стр. 11 Оборудование предприятия.pdf; формулировки сокращены"}
	c.indexTools()
	return c
}

func (c *Catalog) indexTools() {
	c.toolNorm = make([]string, len(c.tools))
	for i, h := range c.tools {
		c.toolNorm[i] = normalize(h.Text)
	}
}

// Text is indexed in overlapping windows; every returned snippet itself contains
// all query terms. Sources always refer to the unmodified input page/line.
func appendExcerpts(dst []excerpt, text, source string) ([]excerpt, error) {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	for start := 0; start < len(runes); start += snippetRunes / 2 {
		if len(dst) >= maxEntries {
			return nil, fmt.Errorf("too many searchable excerpts")
		}
		end := start + snippetRunes
		if end > len(runes) {
			end = len(runes)
		}
		s := string(runes[start:end])
		n := normalize(s)
		if start > 0 {
			s = "…" + s
		}
		if end < len(runes) {
			s += "…"
		}
		dst = append(dst, excerpt{text: s, normalized: n, source: source})
		if end == len(runes) {
			break
		}
	}
	return dst, nil
}

func parseHandbook(input string) ([]excerpt, int, error) {
	pages := strings.Split(input, "\f")
	if len(pages) > 10000 {
		return nil, 0, fmt.Errorf("too many handbook pages")
	}
	var docs []excerpt
	for i, text := range pages {
		var err error
		docs, err = appendExcerpts(docs, text, fmt.Sprintf("Локальное извлечение справочника (handbook.txt), стр. %d", i+1))
		if err != nil {
			return nil, 0, err
		}
	}
	return docs, len(pages), nil
}

func parseCapabilities(input string) ([]excerpt, int, error) {
	if input == "" {
		return nil, 0, nil
	}
	// Remove only the artificial final segment produced by a terminal newline.
	lines := strings.Split(strings.TrimSuffix(input, "\n"), "\n")
	if len(lines) > maxEntries {
		return nil, 0, fmt.Errorf("too many capability lines")
	}
	var docs []excerpt
	for i, line := range lines {
		if len(line) > maxLineBytes {
			return nil, 0, fmt.Errorf("line %d exceeds limit", i+1)
		}
		var err error
		docs, err = appendExcerpts(docs, line, fmt.Sprintf("Локальное извлечение технического DOC (capabilities.txt), строка %d", i+1))
		if err != nil {
			return nil, 0, err
		}
	}
	return docs, len(lines), nil
}
