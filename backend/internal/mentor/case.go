// Package mentor implements the assignment workflow independently of HTTP and storage.
package mentor

import (
	"slices"
	"strings"
)

type Source struct {
	ID        string `json:"id"`
	Reference string `json:"reference"`
	Text      string `json:"text"`
	File      string `json:"file,omitempty"`
}

type Part struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Variants        []string `json:"variants,omitempty"`
	Standard        string   `json:"standard,omitempty"`
	Surfaces        []string `json:"surfaces,omitempty"`
	CastingAccuracy string   `json:"casting_accuracy,omitempty"`
	Sources         []Source `json:"sources"`
}

func Parts() []Part {
	return []Part{shaft("shaft-1"), shaft("shaft-2"), housing("housing-1"), housing("housing-2")}
}

func LookupPart(id string) (Part, bool) {
	if id == "housing-1" || id == "housing-2" {
		return housing(id), true
	}
	if id != "shaft-1" && id != "shaft-2" {
		return Part{}, false
	}
	return shaft(id), true
}

func housing(id string) Part {
	name, accuracy, zones := "Корпус 1", "10-7-7-10 см 0,5", "поверхности с шероховатостью не хуже 2,5, канавка Ø100/Ø110 и конус Ø19,8"
	if id == "housing-2" {
		name, accuracy, zones = "Корпус 2", "11-0-0-10 см 0,8", "поверхности К, Л, канавка Ø67/Ø77 и конус Ø19,8"
	}
	ref := name + ", лист 1, "
	p := Part{ID: id, Name: name, Standard: "7293-85", CastingAccuracy: accuracy}
	base := shaft("shaft-1")
	p.Sources = []Source{
		{"assignment", "Техническое задание, исходные данные", name + ". Мелкосерийное производство. Коэффициент загрузки 0,75.", "assignment.txt"},
		{"material", ref + "основная надпись и п. 1", "ВЧ45, ГОСТ 7293-85. Разрешены заменители ВЧ-50 и ВЧ-60.", id + ".pdf"},
		{"casting", ref + "пп. 2–5", "Отливка 2 класса, группы б. Точность " + accuracy + " ГОСТ 26645-85. Неуказанные литейные радиусы до 4 мм.", id + "-requirements.png"},
		{"defects", ref + "пп. 9–10", "Запрет раковин и пор после механической обработки: " + zones + ". Для остальных поверхностей см. п. 10.", id + "-requirements.png"},
		{"axes", ref + "п. 11", "Непересечение осей К и Л не более 0,04 мм.", id + "-requirements.png"},
		base.Sources[4], base.Sources[5],
	}
	return p
}

func shaft(id string) Part {
	p := Part{ID: id, Name: "Вал 1", Variants: []string{"00"}, Standard: "4543-71",
		Surfaces: []string{"Ø45 h8", "8 сфер Ø23,5H6"}}
	tz := "Вал 1, исполнение 00, рис. 1. Шлицевой конец вала."
	contact := "Проверить прилегание восьми сфер. Пятно контакта 80%."
	point := "5"
	if id == "shaft-2" {
		p.Name = "Вал 2"
		p.Standard = "4543-2016"
		p.Variants = []string{"Вал 2", "Вал 2-01", "Вал 2-02", "Вал 2-03", "Вал 2-04", "Вал 2-05"}
		p.Surfaces = []string{"Ø35 h8", "8 сфер Ø17,5H6", "Ø19,6"}
		tz = "Вал 2. Исполнение в приложенном ТЗ не указано. Запросите уточнение у наставника."
		contact = "Размер по примечанию 2 должен обеспечить 80% прилегания с сопрягаемыми деталями."
		point = "6"
	}
	sheet := p.Name + ", лист 1, "
	p.Sources = []Source{
		{"assignment", "Техническое задание, исходные данные", tz + " Мелкосерийное производство. Коэффициент загрузки 0,75.", "assignment.txt"},
		{"material", sheet + "основная надпись", "Сталь 38Х2МЮА, ГОСТ " + p.Standard + ".", id + ".pdf"},
		{"treatment", sheet + "пп. 1–2", "Твёрдость 25–30 HRC. Азотирование h > 0,35 мм, HV > 850. Поверхности: " + strings.Join(p.Surfaces, ", ") + ". Для шлицев проверить условие по хрупкости слоя.", id + "-requirements.png"},
		{"contact", sheet + "п. " + point, contact, id + "-requirements.png"},
		{"equipment", "Оборудование предприятия, стр. 11, строки 48–49, 52–53", "NC208M — до Ø500 мм и длины 600 мм. NC210M — до Ø500 мм и длины 580 мм. Для SOLEX NL635ZF на одной странице указаны длина 15 мм и 1500 мм при Ø630 мм. Обе записи требуют сверки с паспортом.", "equipment.pdf"},
		{"method", "Учебная инструкция прототипа", "Обоснуйте решение по исходным данным. Отметьте допущения и вопросы для наставника. Окончательный выбор подтверждает специалист.", ""},
	}
	if id == "shaft-2" {
		p.Sources = append(p.Sources, Source{"variants", sheet + "таблица исполнений", "Шесть исполнений: " + strings.Join(p.Variants, ", ") + ". Для -01, -03 и -05 указано покрытие поверхности Л Хтв.24. Варианты -02 и -03 относятся к рис. 2, остальные к рис. 1.", "shaft-2-variants.png"})
	}
	return p
}

func (p Part) HasSource(id string) bool {
	return slices.ContainsFunc(p.Sources, func(s Source) bool { return s.ID == id })
}

type Field struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Source   string `json:"source"`
	Optional bool   `json:"optional,omitempty"`
}

type Instruction struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Instructions string  `json:"instructions"`
	Fields       []Field `json:"fields"`
}

func Instructions(part Part) []Instruction {
	steps := []Instruction{
		{"requirements", "Требования чертежа", "Сверьте ТЗ с основной надписью и техническими требованиями. Перенесите числовые границы со знаком сравнения, укажите все поверхности. Вынесите неоднозначности в вопросы.",
			[]Field{
				{"variant", "Обозначение исполнения", "assignment", false},
				{"material", "Марка стали", "material", false},
				{"standard", "ГОСТ материала", "material", false},
				{"hardness", "Диапазон HRC", "treatment", false},
				{"depth", "Глубина азотирования, мм", "treatment", false},
				{"hv", "Твёрдость слоя, HV", "treatment", false},
				{"surfaces", "Поверхности азотирования", "treatment", false},
				{"contact", "Прилегание, %", "contact", false},
				{"questions", "Что нужно уточнить", "assignment", true},
			}},
		{"blank", "Выбор заготовки", "Предложите тип заготовки с учётом материала и серийности. Обоснуйте выбор и укажите, какие данные потребуются для расчёта припусков.",
			[]Field{
				{"type", "Вид заготовки", "assignment", false},
				{"material", "Марка стали", "material", false},
				{"reason", "Обоснование выбора", "method", false},
				{"allowances", "Основание для расчёта припусков и ограничения", "method", false},
			}},
		{"equipment", "Оборудование и инструмент", "Найдите кандидата в справочнике. Укажите габариты обрабатываемой заготовки и проверьте ограничения. Для инструмента сверьте наличие и отдельно обоснуйте применимость.",
			[]Field{
				{"machine", "Модель станка", "equipment", false},
				{"diameter_mm", "Диаметр заготовки, мм", "equipment", false},
				{"length_mm", "Длина заготовки, мм", "equipment", false},
				{"tool", "Инструмент и ссылка на позицию или запрос на уточнение", "method", false},
				{"reason", "Обоснование и нерешённые вопросы", "method", false},
			}},
		{"route", "Предварительный маршрут", "Опишите последовательность операций, оборудование и контроль требований чертежа. Отдельно укажите, какие допущения должен проверить наставник.",
			[]Field{
				{"operations", "Последовательность операций", "assignment", false},
				{"inspection", "План контроля", "contact", false},
				{"questions", "Допущения и ограничения", "method", false},
			}},
	}
	if part.CastingAccuracy != "" {
		steps[0].Instructions = "Перенесите марку чугуна, точность отливки и допуск осей. Сопоставьте зоны запрета дефектов с п. 9 именно этого корпуса."
		steps[0].Fields = []Field{
			{"material", "Марка чугуна", "material", false},
			{"standard", "ГОСТ материала", "material", false},
			{"casting", "Точность отливки", "casting", false},
			{"zones", "Поверхности с запретом раковин и пор", "defects", false},
			{"axes", "Предел непересечения осей К и Л, мм", "axes", false},
			{"questions", "Что нужно уточнить", "assignment", true},
		}
		steps[1].Fields[1].Label = "Марка чугуна"
		steps[3].Fields[1].Source = "axes"
	}
	return steps
}
