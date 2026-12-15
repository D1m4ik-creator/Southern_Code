package mentor

import "strings"

// Hints never copy source text, model output or the contents of a submitted answer.
type Hint struct {
	Level     int    `json:"level"`
	Text      string `json:"text"`
	Reference string `json:"reference,omitempty"`
	File      string `json:"file,omitempty"`
}

func (t *Task) NextHint(s *Stage, field string) error {
	if !s.Editable() {
		return ErrState
	}
	for _, f := range s.Fields {
		if f.ID != field {
			continue
		}
		h := Hint{Level: len(s.Hints[field]) + 1}
		switch h.Level {
		case 1:
			h.Text = "Какое требование обосновывает ваш ответ в поле «" + f.Label + "»? Какие данные нужно проверить?"
			if field == "contact" {
				h.Text = "Какие поверхности проверяют на прилегание и в каких единицах задано требование?"
			}
		case 2:
			h.Text = "Найдите критерий в инструкции этапа и приложенных документах. Если данных не хватает, задайте вопрос наставнику."
			for _, src := range t.Part.Sources {
				if src.ID != "" && src.ID == f.Source {
					h.Reference, h.File = src.Reference, src.File
					h.Text = "Откройте указанный источник. Найдите требование для выбранного исполнения и сравните с черновиком."
					break
				}
			}
		case 3:
			if s.Draft == nil || strings.TrimSpace(s.Draft.Fields[field]) == "" {
				return Invalid("сначала сохраните свой вариант ответа в черновике")
			}
			h.Text = "Сопоставьте свой вариант с критерием по шагам. Отделите данные документа от своих допущений и объясните выбор со ссылкой на источник."
			switch field {
			case "contact":
				h.Text = "Не путайте количество проверяемых поверхностей с долей контакта. Сравните процент в черновике с требованием к пятну контакта и укажите пункт."
			case "depth", "hv", "hardness", "axes":
				h.Text = "Сверьте единицу измерения и направление ограничения. Строгая граница исключает равенство, а диапазон требует проверки обоих пределов."
			case "material", "standard":
				h.Text = "Разделите обозначение марки и номер стандарта. Сверьте каждый символ по основной надписи и проверьте исполнение."
			case "length_mm", "diameter_mm", "machine":
				h.Text = "Приведите размеры к одним единицам и проверьте каждое ограничение модели отдельно. Противоречащие друг другу значения передайте наставнику."
			}
		default:
			return ErrState
		}
		if s.Hints == nil {
			s.Hints = map[string][]Hint{}
		}
		s.Hints[field] = append(s.Hints[field], h)
		return nil
	}
	return Invalid("укажите поле текущего этапа")
}
