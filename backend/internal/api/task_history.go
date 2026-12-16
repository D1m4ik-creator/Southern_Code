package api

import (
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"math"
	"net/http"
	"strconv"
	"strings"
)

func taskAction(r *http.Request) string {
	for suffix, label := range map[string]string{"/draft": "Сохранён черновик", "/files": "Загружен документ", "/check": "Предварительная проверка", "/submit": "Этап отправлен", "/review": "Решение наставника", "/deadline": "Изменён срок", "/hints": "Открыта подсказка", "/mentor": "Смена наставника", "/comments": "Добавлен комментарий"} {
		if strings.HasSuffix(r.URL.Path, suffix) {
			return label
		}
	}
	return "Изменено задание"
}
func (s *server) taskHistoryRoutes(register func(string, string, endpoint)) {
	register("GET", "/tasks/{task}/history", s.taskHistory)
	register("GET", "/tasks/{task}/history/{revision}", s.taskSnapshot)
	register("POST", "/tasks/{task}/restore", s.restoreTask)
	register("GET", "/tasks/{task}/document-history", s.documentHistory)
}
func (s *server) taskHistory(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if _, err := s.Store.Task(r.Context(), u.Login, r.PathValue("task")); err != nil {
		return err
	}
	before, err := number(r, "before", 0, math.MaxInt64)
	if err != nil {
		return err
	}
	limit, err := number(r, "limit", 30, 100)
	if err != nil {
		return err
	}
	items, err := s.Store.TaskVersions(r.Context(), u.Login, r.PathValue("task"), before, int(limit))
	if err != nil {
		return err
	}
	respond(w, 200, items)
	return nil
}
func (s *server) taskSnapshot(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	version, err := strconv.ParseInt(r.PathValue("revision"), 10, 64)
	if err != nil || version < 1 {
		return mentor.Invalid("неверный номер версии")
	}
	snapshot, err := s.Store.TaskVersion(r.Context(), u.Login, r.PathValue("task"), version)
	if err != nil {
		return err
	}
	safe := snapshot.Task.For(u)
	snapshot.Task = &safe
	respond(w, 200, snapshot)
	return nil
}
func (s *server) restoreTask(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	var input struct {
		Version int64  `json:"version"`
		Source  int64  `json:"source_version"`
		Reason  string `json:"reason"`
	}
	if err := decode(r, &input); err != nil {
		return err
	}
	task, err := s.Store.RestoreTask(r.Context(), u, r.PathValue("task"), input.Version, input.Source, input.Reason)
	if err != nil {
		return err
	}
	respond(w, 200, task.For(u))
	return nil
}
func (s *server) documentHistory(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	task, err := s.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return err
	}
	items, err := s.Store.DocumentHistory(r.Context(), u.Login, task.ID)
	if err != nil {
		return err
	}
	active := []string{}
	replaced := map[string]bool{}
	for _, doc := range task.Documents {
		replaced[doc.Supersedes] = true
	}
	for _, doc := range task.Documents {
		if !replaced[doc.ID] {
			active = append(active, doc.ID)
		}
	}
	respond(w, 200, map[string]any{"items": items, "active_ids": active})
	return nil
}
