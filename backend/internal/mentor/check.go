package mentor

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Findings only advise. A mentor classifies each one on the submitted revision.
type Finding struct {
	ID       string `json:"id"`
	Origin   string `json:"origin"`
	Field    string `json:"field"`
	Message  string `json:"message"`
	Source   string `json:"source"`
	Fragment string `json:"fragment,omitempty"`
}
type Check struct {
	Mode      string    `json:"mode"`
	Summary   string    `json:"summary"`
	Findings  []Finding `json:"findings"`
	Sources   []Source  `json:"sources,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
	Notice    string    `json:"notice,omitempty"`
}

func (s *Stage) CanCheck() error {
	if !s.Editable() || s.Draft == nil {
		return ErrState
	}
	if s.RequireFile && len(s.Draft.Attachments) == 0 {
		return Invalid("приложите файл результата к черновику")
	}
	if len(s.Draft.Attachments) > 0 {
		return nil
	}
	for _, v := range s.Draft.Fields {
		if strings.TrimSpace(v) != "" {
			return nil
		}
	}
	return Invalid("введите хотя бы одно поле результата")
}

func Rules(t *Task, s *Stage, now time.Time) Check {
	c := Check{Mode: "rules", CheckedAt: now, Findings: []Finding{}}
	fields := s.Draft.Fields
	add := func(key, source, msg string) {
		c.Findings = append(c.Findings, Finding{ID: fmt.Sprintf("rule-%d", len(c.Findings)+1), Origin: "rules", Field: key, Message: msg, Source: source, Fragment: Short(fields[key], 300)})
	}
	for _, f := range s.Fields {
		if !f.Optional && fields[f.ID] == "" {
			add(f.ID, f.Source, "Заполните поле «"+f.Label+"».")
		}
	}
	if t.Part.CastingAccuracy != "" && s.ID != "equipment" {
		checkHousing(t.Part, s.ID, fields, add)
		c.Summary = ruleSummary(len(c.Findings))
		return c
	}
	if v := fields["material"]; v != "" && strings.TrimPrefix(normal(v), "СТАЛЬ") != normal("38Х2МЮА") {
		add("material", "material", "Сверьте марку с основной надписью. Указана сталь 38Х2МЮА.")
	}
	switch s.ID {
	case "requirements":
		if t.Variant == "" {
			add("variant", "variants", "В ТЗ не выбрано одно из шести исполнений. Уточните обозначение, рисунок и покрытие поверхности Л у наставника.")
		} else if v := fields["variant"]; v != "" && normal(v) != normal(t.Variant) {
			add("variant", "assignment", "Исполнение расходится с подтверждённым выбором «"+t.Variant+"».")
		}
		for _, expected := range []struct{ key, source, value, label string }{
			{"standard", "material", t.Part.Standard, "ГОСТ " + t.Part.Standard},
			{"hardness", "treatment", "25-30", "25–30 HRC"},
			{"depth", "treatment", ">0.35", "h > 0,35 мм"},
			{"hv", "treatment", ">850", "HV > 850"},
			{"contact", "contact", "80", "80%"},
		} {
			v := fields[expected.key]
			if v != "" && valueOnly(v) != expected.value {
				add(expected.key, expected.source, "Сверьте запись с чертежом. В карточке источника указано «"+expected.label+"».")
			}
		}
		if surfaces := fields["surfaces"]; surfaces != "" {
			for _, expected := range t.Part.Surfaces {
				if !strings.Contains(normal(surfaces), normal(expected)) {
					add("surfaces", "treatment", "Проверьте, указана ли поверхность «"+expected+"».")
				}
			}
		}
	case "equipment":
		machine := normal(fields["machine"])
		maxD, maxL := 0., 0.
		switch machine {
		case "NL635ZF", "SOLEXNL635ZF":
			maxD = 630
			add("machine", "equipment", "На стр. 11 в строках 52 и 53 для SOLEX NL635ZF указаны 15 и 1500 мм. Запросите паспорт, подтвердить длину по этой таблице нельзя.")
		case "NC208M", "TENOLYNC208M":
			maxD, maxL = 500, 600
		case "NC210M", "TENOLYNC210M":
			maxD, maxL = 500, 580
		case "":
		default:
			add("machine", "method", "Для модели нет проверенного числового правила. Приложите подтверждение ограничений из справочника.")
		}
		for _, dim := range []struct {
			key   string
			limit float64
		}{{"diameter_mm", maxD}, {"length_mm", maxL}} {
			if fields[dim.key] == "" {
				continue
			}
			n, err := strconv.ParseFloat(strings.ReplaceAll(fields[dim.key], ",", "."), 64)
			if err != nil || n <= 0 || math.IsNaN(n) || math.IsInf(n, 0) {
				add(dim.key, "method", "Укажите положительный размер в мм числом.")
			} else if dim.limit > 0 && n > dim.limit {
				add(dim.key, "equipment", fmt.Sprintf("Размер %.2f мм превышает указанное ограничение %.0f мм.", n, dim.limit))
			}
		}
	case "route":
		if v := fields["operations"]; v != "" && !strings.Contains(strings.ToLower(v), "азотир") {
			add("operations", "treatment", "В перечне операций не найдено упоминание азотирования. Сверьте с п. 2 чертежа.")
		}
		if v := fields["inspection"]; v != "" && !strings.Contains(v, "80") {
			add("inspection", "contact", "Проверьте, как учтено требование о 80% прилегания.")
		}
	}
	c.Summary = ruleSummary(len(c.Findings))
	return c
}

func ruleSummary(n int) string {
	return fmt.Sprintf("Проверено по учебным правилам. Замечаний для рассмотрения: %d. Решение принимает наставник.", n)
}

func checkHousing(part Part, step string, fields map[string]string, add func(string, string, string)) {
	switch strings.ReplaceAll(normal(fields["material"]), "-", "") {
	case "", "ВЧ45", "ВЧ50", "ВЧ60":
	default:
		add("material", "material", "Сверьте ВЧ45 и разрешённые заменители ВЧ-50 и ВЧ-60.")
	}
	if v := fields["standard"]; v != "" && valueOnly(v) != part.Standard {
		add("standard", "material", "Сверьте ГОСТ 7293-85.")
	}
	if v := fields["casting"]; v != "" && !strings.Contains(normal(v), normal(part.CastingAccuracy)) {
		add("casting", "casting", "Точность отливки по п. 3 — "+part.CastingAccuracy+".")
	}
	if v := fields["axes"]; v != "" && strings.TrimPrefix(strings.TrimPrefix(valueOnly(v), "<="), "≤") != "0.04" {
		add("axes", "axes", "Сверьте предельное непересечение осей К и Л (0,04 мм).")
	}
	if step == "route" && fields["inspection"] != "" && !strings.Contains(normal(fields["inspection"]), "0.04") {
		add("inspection", "axes", "Как будет проверено непересечение осей К и Л в пределах 0,04 мм?")
	}
}

func normal(text string) string {
	return strings.NewReplacer("–", "-", "—", "-", "−", "-", "…", "-", "...", "-", ",", ".", "⌀", "Ø", "Ф", "Ø", "Х", "X", "Н", "H").Replace(strings.ToUpper(strings.Join(strings.Fields(text), "")))
}

func valueOnly(text string) string {
	v := normal(text)
	v = strings.TrimPrefix(v, "ГОСТ")
	v = strings.TrimPrefix(v, "HV")
	v = strings.TrimPrefix(v, "H")
	for _, u := range []string{"HRC", "HV", "ММ", "%"} {
		v = strings.TrimSuffix(v, u)
	}
	return v
}

func Short(text string, limit int) string {
	chars := []rune(text)
	if len(chars) <= limit {
		return text
	}
	return string(chars[:limit]) + "…"
}
