package api

import (
	"net/http"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func (srv *server) timerRoutes(register func(string, string, endpoint)) {
	const path = "/tasks/{task}/stages/{stage}/submissions/{submission}/timer"
	register("GET", path, srv.timer)
	register("POST", path, srv.updateTimer)
}

func (srv *server) timer(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	t, s, err := srv.stage(r, u)
	if err != nil {
		return err
	}
	for _, sub := range s.Submissions {
		if sub.ID == r.PathValue("submission") {
			at := now()
			seconds := int64(0)
			timer := t.ReviewTimers[sub.ID]
			if timer != nil {
				seconds = timer.Elapsed(at)
			}
			respond(w, 200, map[string]any{"version": t.Version, "submission_id": sub.ID, "timer": timer, "elapsed_seconds": seconds, "server_time": at})
			return nil
		}
	}
	return mentor.ErrNotFound
}

func (srv *server) updateTimer(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		revision
		Action  string `json:"action"`
		Seconds *int64 `json:"seconds,omitempty"`
		Reason  string `json:"reason,omitempty"`
	}
	return srv.change(w, r, u, mentor.Mentor, &in, &in.revision, func(t *mentor.Task, s *mentor.Stage) error {
		for i := range s.Submissions {
			sub := &s.Submissions[i]
			if sub.ID != r.PathValue("submission") {
				continue
			}
			if in.Action != "adjust" && sub.ID != s.Latest().ID {
				return mentor.ErrState
			}
			if in.Action == "adjust" && sub.Review == nil && sub.ID != s.Latest().ID {
				return mentor.ErrState
			}
			timed := &mentor.TimedReview{Timer: t.ReviewTimers[sub.ID], Review: sub.Review}
			if err := mentor.UpdateReviewTimer(timed, s.Status == mentor.InReview && sub.ID == s.Latest().ID, in.Action, u.Login, in.Reason, in.Seconds, now()); err != nil {
				return err
			}
			if t.ReviewTimers == nil {
				t.ReviewTimers = map[string]*mentor.ReviewTimer{}
			}
			t.ReviewTimers[sub.ID] = timed.Timer
			return nil
		}
		return mentor.ErrNotFound
	})
}

// reviewWithTimer preserves the existing manually entered minutes when no timer exists.
func reviewWithTimer(t *mentor.Task, s *mentor.Stage, in mentor.ReviewInput, at time.Time) error {
	sub := s.Latest()
	if sub == nil || t.ReviewTimers[sub.ID] == nil {
		return t.Review(s, in, at)
	}
	if in.Minutes != nil {
		return mentor.Invalid("при использовании таймера меняйте время через action=adjust")
	}
	timer := t.ReviewTimers[sub.ID]
	timed := &mentor.TimedReview{Timer: timer}
	if timer.Status == "running" || timer.Status == "paused" {
		if err := mentor.UpdateReviewTimer(timed, true, "finish", t.Mentor.Login, "", nil, at); err != nil {
			return err
		}
	}
	minutes := mentor.TimerMinutes(timed.Timer.Elapsed(at))
	in.Minutes = &minutes
	if err := t.Review(s, in, at); err != nil {
		return err
	}
	t.ReviewTimers[sub.ID] = timed.Timer
	return nil
}
