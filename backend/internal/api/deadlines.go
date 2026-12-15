package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func (s *server) deadlineRoutes(register func(string, string, endpoint)) {
	register("PATCH", "/tasks/{task}/deadline", s.setDeadline)
	register("GET", "/notifications/stream", s.notificationStream)
}

func (s *server) setDeadline(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	var in struct {
		revision
		DueAt json.RawMessage `json:"due_at"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.DueAt == nil {
		return mentor.Invalid("укажите due_at или null")
	}
	var due *time.Time
	if string(in.DueAt) != "null" {
		var at time.Time
		if err := json.Unmarshal(in.DueAt, &at); err != nil || at.IsZero() || at.Year() < 2000 || at.Year() > 9999 {
			return mentor.Invalid("due_at должен быть RFC3339 или null")
		}
		at = at.UTC()
		due = &at
	}
	task, err := s.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return err
	}
	if task.Mentor.Login != u.Login {
		return mentor.ErrNotFound
	}
	if task.Version != in.Version {
		return mentor.ErrConflict
	}
	task.DueAt = due
	if err = s.Store.Save(r.Context(), task, nil); err != nil {
		return err
	}
	if err = s.Store.GenerateOverdue(r.Context()); err != nil {
		return err
	}
	respond(w, 200, task.For(u))
	return nil
}

func parseEventCursor(r *http.Request) (int64, error) {
	value := r.Header.Get("Last-Event-ID")
	if value == "" {
		value = r.URL.Query().Get("after")
	}
	if value == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 0 || id == math.MaxInt64 {
		return 0, mentor.Invalid("неверный ID события")
	}
	return id, nil
}

func (s *server) notificationStream(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	after, err := parseEventCursor(r)
	if err != nil {
		return err
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		return fmt.Errorf("stream unsupported")
	}
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	// Send each persisted event exactly by ID. Clients deduplicate replay after reconnect.
	write := func(event string, id int64, data any) bool {
		encoded, _ := json.Marshal(data)
		_ = controller.SetWriteDeadline(now().Add(5 * time.Second))
		if id > 0 {
			if _, err = fmt.Fprintf(w, "id: %d\n", id); err != nil {
				return false
			}
		}
		if _, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, encoded); err != nil {
			return false
		}
		flusher.Flush()
		_ = controller.SetWriteDeadline(time.Time{})
		return true
	}
	_, _ = fmt.Fprint(w, "retry: 2000\n\n")
	flusher.Flush()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	heartbeats := 0
	for {
		// Recheck both token expiry and DB revocation during an open connection.
		claims, authErr := s.Signer.Access(readCookie(r, accessCookie))
		if authErr == nil {
			var current mentor.User
			current, authErr = s.Store.SessionUser(r.Context(), claims.Subject, claims.SessionID)
			if authErr == nil && (current.Login != u.Login || current.Role != u.Role) {
				authErr = mentor.ErrForbidden
			}
		}
		if authErr != nil {
			write("auth_required", 0, map[string]string{"reason": "session_expired_or_revoked"})
			return nil
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		items, queryErr := s.Store.NotificationsAfter(ctx, u.Login, after, 100)
		cancel()
		if queryErr != nil {
			write("stream_error", 0, map[string]string{"reason": "retry"})
			return nil
		}
		for _, item := range items {
			if !write("notification", item.ID, item) {
				return nil
			}
			after = item.ID
		}
		if len(items) == 100 {
			continue
		}
		heartbeats++
		if heartbeats%15 == 0 {
			_ = controller.SetWriteDeadline(now().Add(5 * time.Second))
			if _, err = fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
				return nil
			}
			flusher.Flush()
			_ = controller.SetWriteDeadline(time.Time{})
		}
		select {
		case <-r.Context().Done():
			return nil
		case <-ticker.C:
		}
	}
}
