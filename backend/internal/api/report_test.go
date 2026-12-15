package api

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/llm"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

type reportModel struct {
	prompt string
	answer string
	err    error
}

func (m *reportModel) CompleteWithFiles(_ context.Context, messages []llm.Message, files []llm.File) (string, error) {
	m.prompt = messages[len(messages)-1].Content
	return m.answer, m.err
}

func TestReportAPI(t *testing.T) {
	w := setup(t)
	task := w.assign("shaft-1")
	path := apiPrefix + "/tasks/" + task.ID + "/report"
	body := map[string]string{"format": "docx"}
	w.request("POST", path, "", body, 401, nil)
	w.request("POST", path, w.mentorToken, map[string]string{"format": "exe"}, 422, nil)
	w.request("POST", path, w.mentorToken, body, 409, nil)
	w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"material": "38Х2МЮА"}})
	w.mutate(&task, "POST", "check", w.traineeToken, nil)
	w.mutate(&task, "POST", "submit", w.traineeToken, nil)
	w.review(&task, mentor.Accepted, "Проверено наставником", false)
	w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"type": "PRIVATE_DRAFT"}})
	w.request("POST", path, w.traineeToken, body, 503, nil)
	model := &reportModel{answer: "Согласованы требования чертежа."}
	w.configure(model)
	doc := w.request("POST", path, w.traineeToken, body, 200, nil)
	if strings.Contains(model.prompt, "PRIVATE_DRAFT") || !strings.Contains(model.prompt, "38Х2МЮА") {
		t.Fatal("unexpected report context")
	}
	z, err := zip.NewReader(bytes.NewReader(doc), int64(len(doc)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	xml, err := io.ReadAll(f)
	if err != nil || bytes.Contains(xml, []byte("PRIVATE_DRAFT")) {
		t.Fatal("bad report")
	}
	for _, s := range []string{"Промежуточный отчёт", model.answer, "38Х2МЮА", "Проверено наставником"} {
		if !bytes.Contains(xml, []byte(s)) {
			t.Errorf("missing %s", s)
		}
	}
	body["format"] = "pdf"
	pdf := w.request("POST", path, w.mentorToken, body, 200, nil)
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatal("invalid PDF")
	}
	w.configure(nil)
	for _, fields := range []map[string]string{
		{"type": "учебная заготовка"},
		{"machine": "NC208M"},
		{"operations": "Учебная последовательность"},
	} {
		w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": fields})
		w.mutate(&task, "POST", "check", w.traineeToken, nil)
		w.mutate(&task, "POST", "submit", w.traineeToken, nil)
		w.review(&task, mentor.Accepted, "Проверено", false)
	}
	w.configure(model)
	w.request("POST", path, w.traineeToken, body, 200, nil)
	if !strings.Contains(model.prompt, "Учебная последовательность") || reportSections(&task, model.answer)[0].Heading != "Итоговый отчёт" {
		t.Fatal("missing final result")
	}
	model.answer = " "
	w.request("POST", path, w.mentorToken, body, 502, nil)
	model.err = &llm.HTTPError{Operation: "cloud_completion", StatusCode: 429}
	if data := w.request("POST", path, w.mentorToken, body, 429, nil); !bytes.Contains(data, []byte("rate_limited")) {
		t.Fatal("expected a rate limit error")
	}
}
