package api

import (
	"context"
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func (s *server) notifications(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if err := s.Store.GenerateOverdue(r.Context()); err != nil {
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
	items, err := s.Store.Notifications(r.Context(), u.Login, before, limit)
	if err != nil {
		return err
	}
	respond(w, 200, items)
	return nil
}

func (s *server) notificationSummary(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if err := s.Store.GenerateOverdue(r.Context()); err != nil {
		return err
	}
	unread, last, err := s.Store.NotificationSummary(r.Context(), u.Login)
	if err != nil {
		return err
	}
	respond(w, 200, map[string]int64{"unread": unread, "last_id": last})
	return nil
}

func (s *server) readNotification(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return mentor.Invalid("проверьте id уведомления")
	}
	if err = s.Store.ReadNotification(r.Context(), u.Login, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type queueItem struct {
	DueAt        *time.Time  `json:"due_at,omitempty"`
	TaskID       string      `json:"task_id"`
	Title        string      `json:"title"`
	Version      int64       `json:"version"`
	Trainee      mentor.User `json:"trainee"`
	StageID      string      `json:"stage_id"`
	StageTitle   string      `json:"stage_title"`
	Kind         string      `json:"kind"`
	Since        time.Time   `json:"since"`
	Help         string      `json:"help,omitempty"`
	SubmissionID string      `json:"submission_id,omitempty"`
	Attempt      int         `json:"attempt"`
	Changed      []string    `json:"changed_fields"`
	Added        int         `json:"added_files"`
	Removed      int         `json:"removed_files"`
	Previous     string      `json:"previous_comment,omitempty"`
}

func (s *server) reviewQueue(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	items, err := s.queue(r.Context(), u, r.URL.Query().Get("kind"), r.URL.Query().Get("trainee"))
	if err != nil {
		return err
	}
	respond(w, 200, items)
	return nil
}

func (s *server) queue(ctx context.Context, u mentor.User, filter, trainee string) ([]queueItem, error) {
	if u.Role != mentor.Mentor {
		return nil, mentor.ErrForbidden
	}
	switch filter {
	case "", "submitted", "resubmitted", "changes_requested", "help":
	default:
		return nil, mentor.Invalid("проверьте тип события")
	}
	tasks, err := s.Store.LearningTasks(ctx, u.Login, trainee)
	if err != nil {
		return nil, err
	}
	items := []queueItem{}
	for i := range tasks {
		t := &tasks[i]
		stage := t.Current()
		if stage == nil {
			continue
		}
		n := len(stage.Submissions)
		q := queueItem{TaskID: t.ID, Title: t.Title, Version: t.Version, Trainee: t.Trainee, StageID: stage.ID, StageTitle: stage.Title, Help: stage.Help, Attempt: n, Changed: []string{}}
		q.DueAt = t.DueAt
		if sub := stage.Latest(); sub != nil {
			q.SubmissionID = sub.ID
			q.Since = sub.SubmittedAt
			q.Kind = "submitted"
			if n > 1 {
				q.Kind = "resubmitted"
				diff := stage.Versions()[n-1]
				q.Changed = diff.ChangedFields
				q.Added = len(diff.Added)
				q.Removed = len(diff.Removed)
				if prev := stage.Submissions[n-2].Review; prev != nil {
					q.Previous = prev.Comment
				}
			}
			if sub.Review != nil {
				q.Kind = mentor.Changes
				q.Since = sub.Review.ReviewedAt
				q.Previous = sub.Review.Comment
			}
			if filter == "" || filter == q.Kind {
				items = append(items, q)
			}
		}
		if stage.Help != "" && (filter == "" || filter == "help") {
			q.Kind = "help"
			q.Since = t.UpdatedAt
			if stage.HelpAt != nil {
				q.Since = *stage.HelpAt
			}
			items = append(items, q)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Since.Before(items[j].Since) })
	return items, nil
}
