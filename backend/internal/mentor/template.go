package mentor

import (
	"fmt"
	"strings"
)

const PlantDepartment = "Конструкторско-технологический отдел АО «Шахтинский завод Гидропривод»"

// Template is a reusable brief. Each assignment snapshots its instructions and criteria.
type Template struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Department string     `json:"department"`
	Steps      []StepSpec `json:"steps"`
}

type StepSpec struct {
	Title        string   `json:"title"`
	Instructions string   `json:"instructions"`
	Criteria     []string `json:"criteria"`
	RequireFile  bool     `json:"require_file"`
}

func Builtins() []Template {
	var templates []Template
	for _, p := range Parts() {
		tpl := Template{ID: p.ID, Name: p.Name, Department: PlantDepartment}
		for _, s := range Instructions(p) {
			spec := StepSpec{Title: s.Title, Instructions: s.Instructions}
			for _, f := range s.Fields {
				if !f.Optional {
					spec.Criteria = append(spec.Criteria, f.Label)
				}
			}
			tpl.Steps = append(tpl.Steps, spec)
		}
		templates = append(templates, tpl)
	}
	return append(templates, Template{ID: "diagram", Name: "Схема рабочего процесса", Department: "Обучение сотрудников", Steps: []StepSpec{
		{Title: "Схема процесса", Instructions: "Опишите процесс из задания и приложите схему. Для каждого перехода укажите условие и ответственного.",
			Criteria: []string{"Указаны начало, результат и ответственные", "Все развилки подписаны", "Есть возврат на доработку"}, RequireFile: true},
	}})
}

func (tpl Template) Validate() error {
	if strings.TrimSpace(tpl.Name) == "" || !ValidText(tpl.Name, 140) || strings.TrimSpace(tpl.Department) == "" || !ValidText(tpl.Department, 180) {
		return Invalid("укажите название шаблона и подразделение")
	}
	if len(tpl.Steps) < 1 || len(tpl.Steps) > 12 {
		return Invalid("в шаблоне должно быть от 1 до 12 этапов")
	}
	for _, spec := range tpl.Steps {
		if strings.TrimSpace(spec.Title) == "" || !ValidText(spec.Title, 140) || strings.TrimSpace(spec.Instructions) == "" || !ValidText(spec.Instructions, 2500) {
			return Invalid("у каждого этапа должны быть заголовок и инструкция")
		}
		if len(spec.Criteria) < 1 || len(spec.Criteria) > 12 {
			return Invalid("у каждого этапа должно быть от 1 до 12 критериев")
		}
		for _, criterion := range spec.Criteria {
			if strings.TrimSpace(criterion) == "" || !ValidText(criterion, 400) {
				return Invalid("критерий должен содержать от 1 до 400 символов")
			}
		}
	}
	return nil
}

func (tpl Template) instantiate() (Part, []Stage) {
	part := Part{ID: tpl.ID, Name: tpl.Name}
	stages := make([]Stage, 0, len(tpl.Steps))
	for i, step := range tpl.Steps {
		id := fmt.Sprintf("step-%d", i+1)
		part.Sources = append(part.Sources, Source{ID: id, Reference: "Критерии наставника. " + step.Title, Text: strings.Join(step.Criteria, "\n")})
		instruction := Instruction{ID: id, Title: step.Title, Instructions: step.Instructions,
			Fields: []Field{{"result", "Результат и обоснование", id, false}, {"questions", "Вопросы наставнику", id, true}}}
		stages = append(stages, Stage{Instruction: instruction, Criteria: step.Criteria, RequireFile: step.RequireFile})
	}
	return part, stages
}
