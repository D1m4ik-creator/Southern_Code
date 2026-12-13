package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/report"
)

func (srv *server) report(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		Format string `json:"format"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	var mime string
	switch in.Format {
	case "pdf":
		mime = "application/pdf"
	case "docx":
		mime = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	default:
		return mentor.Invalid("укажите формат docx или pdf")
	}
	t, err := srv.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return err
	}
	if len(t.Stages) == 0 || t.Stages[0].Status != mentor.Accepted {
		return mentor.ErrState
	}
	if srv.Assistant.Model == nil {
		fail(w, 503, "ai_disabled", "для отчёта подключите GigaChat")
		return nil
	}
	release, err := srv.acquireModel()
	if err != nil {
		return err
	}
	defer release()
	summary, err := srv.Assistant.ReportSummary(r.Context(), t)
	if err != nil {
		return err
	}
	data, err := report.Render(in.Format, t.Title, reportSections(t, summary))
	if err != nil {
		return err
	}
	// A handover or edit during generation invalidates the snapshot.
	current, err := srv.Store.Task(r.Context(), u.Login, t.ID)
	if err != nil {
		return err
	}
	if current.Version != t.Version {
		return mentor.ErrConflict
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"report-%s-v%d.%s\"", t.ID, t.Version, in.Format))
	_, err = w.Write(data)
	return err
}

func reportSections(t *mentor.Task, summary string) []report.Section {
	status := "Промежуточный отчёт"
	if t.CompletedAt != nil {
		status = "Итоговый отчёт"
	}
	info := fmt.Sprintf("%s\nСтажёр — %s\nНаставник — %s\nВерсия задания — %d", t.Department, t.Trainee.Name, t.Mentor.Name, t.Version)
	if t.Variant != "" {
		info += "\nИсполнение — " + t.Variant
	}
	sections := []report.Section{
		{Heading: status, Text: info},
		{Heading: "Резюме GigaChat", Text: summary},
	}
	for i, s := range t.Stages {
		if s.Status != mentor.Accepted {
			continue
		}
		sub := s.Latest()
		var body strings.Builder
		for _, f := range s.Fields {
			if value := sub.Work.Fields[f.ID]; value != "" {
				fmt.Fprintf(&body, "%s — %s\n", f.Label, value)
			}
		}
		if n := len(sub.Work.Attachments); n > 0 {
			fmt.Fprintf(&body, "Файлов в принятой версии — %d. Содержимое в отчёт не включено.\n", n)
		}
		if review := sub.Review; review != nil {
			fmt.Fprintf(&body, "Версия %d принята %s. Наставник — %s.\n%s", len(s.Submissions), review.ReviewedAt.Format("02.01.2006"), review.Author, review.Comment)
		}
		sections = append(sections, report.Section{Heading: fmt.Sprintf("%d. %s", i+1, s.Title), Text: strings.TrimSpace(body.String())})
	}
	var sources []string
	for _, src := range t.Part.Sources {
		sources = append(sources, src.Reference)
	}
	if len(sources) > 0 {
		sections = append(sections, report.Section{Heading: "Источники задания", Text: strings.Join(sources, "\n")})
	}
	return sections
}
