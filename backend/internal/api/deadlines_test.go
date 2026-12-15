package api

import (
	"bufio"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func TestDeadlinesArePersistentScopedAndDeduplicated(t *testing.T) {
	w := setup(t)
	task := w.assign("shaft-1")
	path := apiPrefix + "/tasks/" + task.ID + "/deadline"
	in := map[string]any{"version": task.Version, "due_at": now().Add(-time.Hour).Format(time.RFC3339)}
	w.request("PATCH", path, w.traineeToken, in, 403, nil)
	w.request("PATCH", path, w.mentorToken, in, 200, &task)
	if task.DueAt == nil {
		t.Fatal("deadline lost")
	}
	w.request("PATCH", path, w.mentorToken, in, 409, nil)
	for range 2 {
		if err := w.db.GenerateOverdue(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	var events []mentor.Notification
	w.request("GET", apiPrefix+"/notifications", w.mentorToken, nil, 200, &events)
	if len(events) != 1 || events[0].Kind != "overdue" {
		t.Fatal(events)
	}
	w.request("GET", apiPrefix+"/notifications", w.traineeToken, nil, 200, &events)
	if len(events) != 2 || events[0].Kind != "overdue" {
		t.Fatal(events)
	}
	var cleared mentor.Task
	w.request("PATCH", path, w.mentorToken, map[string]any{"version": task.Version, "due_at": nil}, 200, &cleared)
	if cleared.DueAt != nil {
		t.Fatal("not cleared")
	}
	task = cleared
	w.request("PATCH", path, w.mentorToken, map[string]any{"version": task.Version, "due_at": "wrong"}, 422, nil)
	w.request("PATCH", path, w.mentorToken, map[string]any{"version": task.Version}, 422, nil)
	// Completed assignments never generate a new overdue episode.
	for i := range task.Stages {
		task.Stages[i].Status = mentor.Accepted
	}
	past := now().Add(-2 * time.Hour)
	task.DueAt = &past
	if err := w.db.Save(t.Context(), &task, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.db.GenerateOverdue(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.request("GET", apiPrefix+"/notifications", w.mentorToken, nil, 200, &events)
	if len(events) != 1 {
		t.Fatal("completed task produced another overdue", events)
	}
}

func TestEventCursorValidation(t *testing.T) {
	for _, value := range []string{"-1", "bad", "9223372036854775807"} {
		req := httptest.NewRequest("GET", "/notifications/stream?after="+value, nil)
		if _, err := parseEventCursor(req); err == nil {
			t.Fatal(value)
		}
	}
	req := httptest.NewRequest("GET", "/notifications/stream?after=1", nil)
	req.Header.Set("Last-Event-ID", "42")
	if cursor, err := parseEventCursor(req); err != nil || cursor != 42 {
		t.Fatal(cursor, err)
	}
}

func TestNotificationStreamReplaysAndStopsAfterRevocation(t *testing.T) {
	w := setup(t)
	task := w.assign("shaft-1")
	var events []mentor.Notification
	w.request("GET", apiPrefix+"/notifications", w.traineeToken, nil, 200, &events)
	if len(events) != 1 {
		t.Fatal(events)
	}
	w.request("GET", apiPrefix+"/notifications/stream?after=-1", w.traineeToken, nil, 422, nil)
	server := httptest.NewServer(w.handler)
	defer server.Close()
	client := http.Client{Timeout: 6 * time.Second}
	req, _ := http.NewRequestWithContext(t.Context(), "GET", server.URL+apiPrefix+"/notifications/stream", nil)
	webCredentials(req, w.traineeToken)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	reader := bufio.NewReader(res.Body)
	readEvent := func() string {
		t.Helper()
		var out strings.Builder
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			out.WriteString(line)
			if line == "\n" && strings.Contains(out.String(), "event:") {
				return out.String()
			}
		}
	}
	first := readEvent()
	if !strings.Contains(first, "event: notification") || !strings.Contains(first, task.ID) {
		t.Fatal(first)
	}
	if err := w.db.RevokeAllSessions(t.Context(), "trainee"); err != nil {
		t.Fatal(err)
	}
	if text := readEvent(); !strings.Contains(text, "event: auth_required") {
		t.Fatal(text)
	}
	// Reconnect only with a fresh session and replay strictly after the cursor.
	w.traineeToken = w.login("trainee")
	w.mutate(&task, "POST", "comments", w.mentorToken, map[string]any{"text": "Новое замечание"})
	req, _ = http.NewRequestWithContext(t.Context(), "GET", fmt.Sprintf("%s%s/notifications/stream?after=0", server.URL, apiPrefix), nil)
	req.Header.Set("Last-Event-ID", fmt.Sprint(events[0].ID))
	webCredentials(req, w.traineeToken)
	second, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Body.Close()
	reader = bufio.NewReader(second.Body)
	replay := readEvent()
	if !strings.Contains(replay, `"kind":"comment"`) || strings.Contains(replay, `"kind":"assigned"`) {
		t.Fatal(replay)
	}
}
