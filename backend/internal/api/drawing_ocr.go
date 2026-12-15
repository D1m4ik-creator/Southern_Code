package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"golang.org/x/image/draw"
)

func automaticFindingLocation(hash string, f mentor.Finding) []drawingMatch {
	for _, query := range []string{f.Field, f.Fragment, f.Source, f.Message} {
		if matches := curatedLocations(hash, query, 1); len(matches) > 0 {
			return matches
		}
	}
	return nil
}

const shaftRequirementsSHA = "06c18ddaae69c3f86513fe289896046c38994897f59a9327feaaa5d4077626f4"

func normalizeDrawing(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
func curatedLocations(hash, query string, page int) []drawingMatch {
	out := []drawingMatch{}
	if hash != shaftRequirementsSHA || page != 1 {
		return out
	}
	n := normalizeDrawing(query)
	switch n {
	case "contact":
		n = "контакт"
	case "material":
		n = "материал"
	case "treatment", "depth", "surfaces":
		n = "азотирование"
	case "hardness":
		n = "hrc"
	case "standard":
		n = "4543"
	case "edge":
		n = "кромки"
	case "angle":
		n = "угол"
	}
	entries := []struct {
		keys         []string
		point, quote string
		y, h         float64
	}{
		{[]string{"кром", "02", "п3"}, "3", "Острые кромки притупить 0,2×45°", .416, .029},
		{[]string{"контакт", "прилег", "80", "п5"}, "5", "Поверхности 8-ми сфер Ø23,5H6 проверять на прилегание. Пятно контакта 80%", .493, .047},
		{[]string{"угл", "угол", "смежн", "п6"}, "6", "Отклонение центрового угла между осями двух любых смежных отверстий не более ±5′", .541, .046},
		{[]string{"азот", "hv", "п2"}, "2", "Азотировать h>0,35 мм; HV>850", .315, .1},
		{[]string{"hrc", "2530", "п1"}, "1", "25…30 HRC", .29, .025},
		{[]string{"материал", "38х2мюа", "4543"}, "основная надпись", "Сталь 38Х2МЮА ГОСТ 4543-71", .937, .035},
	}
	for _, e := range entries {
		for _, k := range e.keys {
			// A numeric alias or a point ID must not match part of an unrelated number.
			if n == k || (strings.IndexFunc(k, unicode.IsDigit) < 0 && strings.Contains(n, k)) ||
				(len([]rune(n)) >= 3 && strings.Contains(normalizeDrawing(e.quote), n) && strings.IndexFunc(n, unicode.IsLetter) >= 0) {
				out = append(out, drawingMatch{Method: "verified_sha256", Page: 1, Point: e.point, Quote: e.quote, Rect: []float64{.308, e.y, .67, e.h}, Confidence: 1})
				break
			}
		}
	}
	return out
}

type limitedOutput struct{ bytes.Buffer }

func (w *limitedOutput) Write(b []byte) (int, error) {
	if w.Len()+len(b) > 4<<20 {
		return 0, io.ErrShortBuffer
	}
	return w.Buffer.Write(b)
}
func localCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"OMP_THREAD_LIMIT=1"}
	for _, key := range []string{"PATH", "SystemRoot", "TESSDATA_PREFIX", "TEMP", "TMP", "TMPDIR", "LANG", "FONTCONFIG_PATH"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	var out limitedOutput
	cmd.Stdout = &out
	err := cmd.Run()
	return out.Bytes(), err
}
func ocrLocations(ctx context.Context, data []byte, contentType, query string, page int) ([]drawingMatch, string) {
	empty := []drawingMatch{}
	if _, err := exec.LookPath("tesseract"); err != nil {
		return empty, "Локальный Tesseract недоступен. Используйте Docker-образ с OCR."
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "southern-ocr-")
	if err != nil {
		return empty, "Не удалось подготовить OCR"
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(dir, "input")
	if contentType == "application/pdf" {
		input += ".pdf"
		if err = os.WriteFile(input, data, 0600); err != nil {
			return empty, "Не удалось прочитать PDF"
		}
		target := filepath.Join(dir, "page")
		_, err = localCommand(ctx, "pdftoppm", "-f", strconv.Itoa(page), "-l", strconv.Itoa(page), "-singlefile", "-scale-to", "2400", "-png", input, target)
		if err != nil {
			return empty, "Не удалось прочитать страницу PDF. Проверьте номер страницы и наличие Poppler."
		}
		input = target + ".png"
	} else {
		if page != 1 {
			return empty, "Изображение содержит только страницу 1"
		}
		cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || int64(cfg.Width)*int64(cfg.Height) > 50_000_000 {
			return empty, "Изображение повреждено или превышает 50 Мп"
		}
		im, _, e := image.Decode(bytes.NewReader(data))
		if e != nil {
			return empty, "Не удалось открыть изображение"
		}
		width, height := cfg.Width, cfg.Height
		if width > 2400 || height > 2400 {
			ratio := 2400.0 / float64(max(width, height))
			target := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(width)*ratio)), max(1, int(float64(height)*ratio))))
			draw.ApproxBiLinear.Scale(target, target.Bounds(), im, im.Bounds(), draw.Src, nil)
			im = target
		}
		input += ".png"
		f, e := os.Create(input)
		if e != nil {
			return empty, "Не удалось подготовить изображение"
		}
		e = png.Encode(f, im)
		f.Close()
		if e != nil {
			return empty, "Не удалось подготовить изображение"
		}
	}
	// Tesseract biases ambiguous glyphs toward its first language.
	languages := "rus+eng"
	for _, r := range query {
		if unicode.Is(unicode.Latin, r) {
			languages = "eng+rus"
			break
		}
		if unicode.Is(unicode.Cyrillic, r) {
			break
		}
	}
	output, err := localCommand(ctx, "tesseract", input, "stdout", "-l", languages, "--psm", "11", "tsv")
	if err != nil {
		return empty, "OCR не завершён. Проверьте локальные языковые пакеты rus+eng и лимит 35 секунд."
	}
	return parseOCR(output, query, page), ""
}

type ocrLine struct {
	text                     string
	left, top, right, bottom int
	confidence               float64
	count                    int
}

func parseOCR(data []byte, query string, page int) []drawingMatch {
	out := []drawingMatch{}
	reader := csv.NewReader(bufio.NewReader(bytes.NewReader(data)))
	reader.Comma = '\t'
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	lines := map[string]*ocrLine{}
	order := []string{}
	width, height := 0, 0
	for {
		cols, err := reader.Read()
		if err != nil {
			break
		}
		if len(cols) < 12 || cols[0] == "level" {
			continue
		}
		num := func(i int) int { n, _ := strconv.Atoi(cols[i]); return n }
		if cols[0] == "1" {
			width, height = num(8), num(9)
		}
		if cols[0] != "5" || strings.TrimSpace(cols[11]) == "" {
			continue
		}
		key := strings.Join(cols[1:5], "/")
		line := lines[key]
		if line == nil {
			line = &ocrLine{left: num(6), top: num(7), right: num(6) + num(8), bottom: num(7) + num(9)}
			lines[key] = line
			order = append(order, key)
		}
		line.left = min(line.left, num(6))
		line.top = min(line.top, num(7))
		line.right = max(line.right, num(6)+num(8))
		line.bottom = max(line.bottom, num(7)+num(9))
		line.text += cols[11] + " "
		conf, _ := strconv.ParseFloat(cols[10], 64)
		line.confidence += conf
		line.count++
	}
	if width <= 0 || height <= 0 {
		return out
	}
	needle := normalizeDrawing(query)
	for _, key := range order {
		l := lines[key]
		if needle != "" && strings.Contains(normalizeDrawing(l.text), needle) && l.confidence/float64(l.count) >= 30 {
			out = append(out, drawingMatch{Method: "local_ocr", Page: page, Quote: strings.TrimSpace(l.text), Rect: []float64{float64(l.left) / float64(width), float64(l.top) / float64(height), float64(l.right-l.left) / float64(width), float64(l.bottom-l.top) / float64(height)}, Confidence: l.confidence / float64(l.count) / 100})
		}
	}
	return out
}
