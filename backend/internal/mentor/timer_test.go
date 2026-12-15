package mentor

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestReviewTimerPausesCorrectionsAndHistory(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	record := &TimedReview{}
	change := func(action string, offset int, reason string, seconds *int64) {
		t.Helper()
		if err := UpdateReviewTimer(record, true, action, "mentor", reason, seconds, at.Add(time.Duration(offset)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	change("start", 0, "", nil)
	change("pause", 30, "", nil)
	if record.Timer.Elapsed(at.Add(time.Hour)) != 30 {
		t.Fatal("pause accumulated time")
	}
	change("resume", 300, "", nil)
	change("finish", 340, "", nil)
	if record.Timer.Elapsed(at.Add(time.Hour)) != 70 || TimerMinutes(70) != 2 {
		t.Fatal("active intervals lost")
	}
	if err := UpdateReviewTimer(record, true, "resume", "mentor", "", nil, at); !errors.Is(err, ErrState) {
		t.Fatal("completed timer restarted")
	}
	mins := 2
	record.Review = &Review{ReviewInput: ReviewInput{Minutes: &mins}}
	seconds := int64(90)
	if err := UpdateReviewTimer(record, false, "adjust", "mentor", "обсуждение не относится к проверке", &seconds, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if *record.Review.Minutes != 2 || record.Timer.Seconds != 90 || len(record.Timer.Events) != 5 {
		t.Fatal("correction not reflected")
	}
	e := record.Timer.Events[4]
	if e.BeforeSeconds != 70 || e.AfterSeconds != 90 || e.Author != "mentor" || e.Reason == "" {
		t.Fatal("audit missing")
	}
	before, _ := json.Marshal(record)
	if err := UpdateReviewTimer(record, false, "adjust", "mentor", "", &seconds, at); err == nil {
		t.Fatal("missing reason allowed")
	}
	after, _ := json.Marshal(record)
	if string(before) != string(after) {
		t.Fatal("invalid operation mutated timer")
	}
}

func TestReviewTimerPrivacyAndPersistence(t *testing.T) {
	timer := &ReviewTimer{Status: "paused", Seconds: 11}
	task := &Task{ReviewTimers: map[string]*ReviewTimer{"one": timer}, Stages: []Stage{}}
	for _, role := range []string{Mentor, Trainee, Admin} {
		view := task.For(User{Role: role})
		if view.ReviewTimers != nil {
			t.Fatal("private audit exposed")
		}
	}
	data, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}
	var loaded Task
	if err = json.Unmarshal(data, &loaded); err != nil || loaded.ReviewTimers["one"].Seconds != 11 {
		t.Fatal("timer not persisted")
	}
	if task.ReviewTimers["one"] != timer {
		t.Fatal("projection changed persisted state")
	}
}
