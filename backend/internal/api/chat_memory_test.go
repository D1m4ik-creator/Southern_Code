package api

import (
	"context"
	"strings"
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/gigachat"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

type memoryModel struct{ messages []gigachat.Message }

func (m *memoryModel) CompleteWithFiles(ctx context.Context, messages []gigachat.Message, files []gigachat.File) (string, error) {
	m.messages = messages
	return "Продолжим работу.", nil
}

func TestRESTChatPreviousStageMemory(t *testing.T) {
	w := setup(t)
	task := w.assign("shaft-1")
	other := w.assign("shaft-1")
	if len(task.Stages) < 3 {
		t.Fatal("need three stages")
	}
	previous, current, future := task.Stages[0].ID, task.Stages[1].ID, task.Stages[2].ID
	save := func(task *mentor.Task, stage, login, question string) {
		t.Helper()
		turn := mentor.Turn{Question: question, Answer: "Ответ " + question, TaskVersion: task.Version}
		if err := w.db.SaveTurn(t.Context(), task, stage, login, &turn); err != nil {
			t.Fatal(err)
		}
	}
	save(&task, previous, "trainee", "remember-earlier")
	save(&task, previous, "mentor", "secret-other-login")
	save(&other, previous, "trainee", "secret-other-task")
	save(&task, future, "trainee", "secret-future-stage")
	for _, q := range []string{"old-current", "current-two", "current-three", "current-four"} {
		save(&task, current, "trainee", q)
	}
	w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"material": "38Х2МЮА"}})
	w.mutate(&task, "POST", "check", w.traineeToken, nil)
	w.mutate(&task, "POST", "submit", w.traineeToken, nil)
	w.review(&task, mentor.Accepted, "Проверено", false)
	model := new(memoryModel)
	w.configure(model)
	path := apiPrefix + "/tasks/" + task.ID + "/stages/" + current + "/chat"
	var turn mentor.Turn
	w.request("POST", path, w.traineeToken, map[string]string{"question": "continue-now"}, 201, &turn)
	var text strings.Builder
	for _, msg := range model.messages {
		text.WriteString(msg.Content)
	}
	prompt := text.String()
	if !strings.Contains(prompt, "remember-earlier") || !strings.Contains(prompt, "Этап 1 (ID: "+previous+")") {
		t.Fatal("missing labeled earlier stage")
	}
	for _, secret := range []string{"secret-other-login", "secret-other-task", "secret-future-stage", "old-current"} {
		if strings.Contains(prompt, secret) {
			t.Fatalf("unexpected memory: %s", secret)
		}
	}
	if len(model.messages) > 10 {
		t.Fatalf("unbounded history: %d messages", len(model.messages))
	}
	var history []mentor.Turn
	w.request("GET", path, w.traineeToken, nil, 200, &history)
	if len(history) != 5 || history[0].Question != "continue-now" {
		t.Fatalf("current history changed: %+v", history)
	}
	for _, item := range history {
		if strings.Contains(item.Question, "Этап") || item.Question == "remember-earlier" {
			t.Fatal("persisted or exposed cross-stage memory")
		}
	}
}
