package api

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func TestReviewCompletesTimerAndPreservesLegacyMinutes(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	since := at.Add(-65 * time.Second)
	task := &mentor.Task{Mentor: mentor.User{Login: "mentor"}, Stages: []mentor.Stage{{Status: mentor.InReview, Submissions: []mentor.Submission{{ID: "one"}}}}, ReviewTimers: map[string]*mentor.ReviewTimer{"one": {Status: "running", RunningSince: &since, Events: []mentor.TimerEvent{}}}}
	if err := reviewWithTimer(task, &task.Stages[0], mentor.ReviewInput{Decision: mentor.Accepted}, at); err != nil {
		t.Fatal(err)
	}
	if timer := task.ReviewTimers["one"]; timer.Status != "completed" || timer.Seconds != 65 {
		t.Fatal("timer not closed with review")
	}
	if mins := task.Stages[0].Latest().Review.Minutes; mins == nil || *mins != 2 {
		t.Fatal("analytics minutes missing")
	}
	// A failing expert decision must not stop the clock.
	task.Stages[0].Status = mentor.InReview
	task.ReviewTimers["one"] = &mentor.ReviewTimer{Status: "running", RunningSince: &since}
	if err := reviewWithTimer(task, &task.Stages[0], mentor.ReviewInput{Decision: "bad"}, at); err == nil {
		t.Fatal("bad decision allowed")
	}
	if task.ReviewTimers["one"].Status != "running" {
		t.Fatal("invalid review stopped timer")
	}
}

func TestTimerRESTAccessAndVersioning(t *testing.T) {
	w := setup(t)
	task := w.assign("shaft-1")
	stage := &task.Stages[0]
	stage.Status = mentor.InReview
	stage.Submissions = []mentor.Submission{{ID: "timer-sub", SubmittedAt: time.Now(), Work: mentor.Work{Fields: map[string]string{}}}}
	if err := w.db.Save(t.Context(), &task, nil); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("%s/tasks/%s/stages/%s/submissions/timer-sub/timer", apiPrefix, task.ID, stage.ID)
	w.request("GET", path, w.traineeToken, nil, 403, nil)
	w.request("POST", path, w.traineeToken, map[string]any{"version": task.Version, "action": "start"}, 403, nil)
	var view struct {
		Version int64
		Timer   *mentor.ReviewTimer
	}
	w.request("GET", path, w.mentorToken, nil, 200, &view)
	version := view.Version
	w.request("POST", path, w.mentorToken, map[string]any{"version": version, "action": "start"}, 200, nil)
	w.request("POST", path, w.mentorToken, map[string]any{"version": version, "action": "pause"}, 409, nil)
	w.request("GET", path, w.mentorToken, nil, 200, &view)
	if view.Timer.Status != "running" {
		t.Fatal("clock not started")
	}
	w.request("POST", path, w.mentorToken, map[string]any{"version": view.Version, "action": "adjust", "seconds": 60}, 422, nil)
	w.request("POST", path, w.mentorToken, map[string]any{"version": view.Version, "action": "pause"}, 200, nil)
	var data map[string]json.RawMessage
	w.request("GET", apiPrefix+"/tasks/"+task.ID, w.traineeToken, nil, 200, &data)
	if _, ok := data["review_timers"]; ok {
		t.Fatal("private timer exposed")
	}
}
