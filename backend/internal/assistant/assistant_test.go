package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/gigachat"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/llm"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

type imageModel struct {
	stub
	got []llm.File
}

func (*imageModel) SupportsFile(kind string) bool { return kind == "image/png" }

func (m *imageModel) CompleteWithFiles(ctx context.Context, messages []llm.Message, files []llm.File) (string, error) {
	m.got = files
	return m.stub.CompleteWithFiles(ctx, messages, files)
}

func TestReviewKeepsImageAndDisclosesSkippedPDF(t *testing.T) {
	model := &imageModel{stub: stub{reply: `{"summary":"Передано наставнику","findings":[]}`}}
	task, err := mentor.NewTask("Тема", "Сверьте схему", mentor.Builtins()[0],
		mentor.User{Role: mentor.Mentor}, mentor.User{Role: mentor.Trainee}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s := task.Current()
	s.Draft = &mentor.Work{Fields: map[string]string{"material": "Ст3"}}
	result, err := (Engine{Model: model}).Check(t.Context(), task, s, []llm.File{
		{Name: "scheme.png", ContentType: "image/png"},
		{Name: "drawing.pdf", ContentType: "application/pdf"},
	})
	if err != nil || len(model.got) != 1 || model.got[0].Name != "scheme.png" ||
		!strings.Contains(result.Notice, "PDF") || !strings.Contains(model.messages[1].Content, "PDF") {
		t.Fatalf("image context or PDF notice lost: %+v, %v", result, err)
	}
}

type stub struct {
	reply    string
	messages []gigachat.Message
	err      error
}

func (s *stub) CompleteWithFiles(ctx context.Context, m []gigachat.Message, files []gigachat.File) (string, error) {
	s.messages = m
	return s.reply, s.err
}

func TestSkipEmptyOptionalFinding(t *testing.T) {
	task, _ := mentor.NewTask("Тема", "", mentor.Builtins()[0], mentor.User{Role: mentor.Mentor}, mentor.User{Role: mentor.Trainee}, time.Now())
	step := task.Current()
	step.Draft = &mentor.Work{Fields: map[string]string{"material": "45"}}
	engine := Engine{Model: &stub{reply: `{"summary":"Заполните вопросы","findings":[{"field":"questions","message":"Пусто","source":"material"}]}`}}
	for _, filled := range []bool{false, true} {
		if filled {
			step.Draft.Fields["questions"] = "Вопрос"
		}
		got, err := engine.Check(t.Context(), task, step, nil)
		if err != nil || strings.Contains(got.Summary, "Заполните") != filled || (got.Findings[len(got.Findings)-1].Origin == "gigachat") != filled {
			t.Fatal(got, err)
		}
	}
}

func TestModelContextAndValidation(t *testing.T) {
	model := &stub{}
	engine := Engine{Model: model}
	task, err := mentor.NewTask("Тема", "Проверь выдачу", mentor.Builtins()[0],
		mentor.User{Role: mentor.Mentor}, mentor.User{Role: mentor.Trainee}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s := task.Current()
	s.FeedbackDraft = "неопубликовано"
	s.Draft = &mentor.Work{Fields: map[string]string{"material": "Ст3", "questions": "Мой комментарий"}}
	model.reply = `{"summary":"Требуется проверка","findings":[{"field":"material","source":"material","message":"Уточните материал"}]}`
	result, err := engine.Check(t.Context(), task, s, nil)
	if err != nil {
		t.Fatal(err)
	}
	last := result.Findings[len(result.Findings)-1]
	if result.Mode != "gigachat" || len(result.Findings) < 2 || last.Fragment != "Ст3" || last.Origin != "gigachat" {
		t.Fatalf("wrong result: %+v", result)
	}
	if len(model.messages) != 2 || model.messages[0].Role != "system" || strings.Contains(model.messages[1].Content, "неопубликовано") {
		t.Fatal("context boundaries")
	}
	for _, required := range []string{"Вал 1", "Проверь выдачу", "Мой комментарий", "ГОСТ 4543-71"} {
		if !strings.Contains(model.messages[1].Content, required) {
			t.Errorf("context missing %s", required)
		}
	}
	for _, bad := range []string{`{}`, `{"summary":"OK","findings":null}`, `{"summary":"OK","findings":[{"field":"material","source":"invented","message":"fake"}]}`,
		`{"summary":"OK","findings":[{"field":"secret","source":"material","message":"fake"}]}`} {
		model.reply = bad
		if _, err := engine.Check(t.Context(), task, s, nil); !errors.Is(err, ErrOutput) {
			t.Errorf("malformed answer accepted: %s", bad)
		}
	}
	model.err = errors.New("secret")
	if _, err := engine.Chat(t.Context(), task, s, "?", "material", nil, nil); !errors.Is(err, ErrProvider) || strings.Contains(err.Error(), "secret") {
		t.Fatalf("provider error: %v", err)
	}
	if _, err := engine.Chat(t.Context(), task, s, "?", "other-file", nil, nil); !errors.Is(err, mentor.ErrInvalid) {
		t.Fatal("invalid source")
	}
}
