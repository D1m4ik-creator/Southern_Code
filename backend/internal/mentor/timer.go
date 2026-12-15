package mentor

import (
	"strings"
	"time"
)

// ReviewTimer belongs to one immutable submission. Seconds excludes pauses.
type ReviewTimer struct {
	Status       string       `json:"status"`
	Seconds      int64        `json:"seconds"`
	RunningSince *time.Time   `json:"running_since,omitempty"`
	Events       []TimerEvent `json:"events"`
}

type TimerEvent struct {
	Action        string    `json:"action"`
	Author        string    `json:"author"`
	At            time.Time `json:"at"`
	BeforeSeconds int64     `json:"before_seconds"`
	AfterSeconds  int64     `json:"after_seconds"`
	Reason        string    `json:"reason,omitempty"`
}

type TimedReview struct {
	Timer  *ReviewTimer
	Review *Review
}

func (t *ReviewTimer) Elapsed(at time.Time) int64 {
	seconds := t.Seconds
	if t.RunningSince != nil && at.After(*t.RunningSince) {
		seconds += int64(at.Sub(*t.RunningSince) / time.Second)
	}
	return seconds
}

// UpdateReviewTimer is called only after the HTTP layer checks mentor ownership.
func UpdateReviewTimer(sub *TimedReview, inReview bool, action, actor, reason string, seconds *int64, at time.Time) error {
	reason = strings.TrimSpace(reason)
	if !ValidText(reason, 1000) {
		return Invalid("причина должна быть не длиннее 1000 символов")
	}
	if action != "adjust" && seconds != nil {
		return Invalid("seconds доступно только для adjust")
	}
	if action == "adjust" && (seconds == nil || *seconds < 0 || *seconds > 86400 || reason == "") {
		return Invalid("для adjust нужны seconds от 0 до 86400 и причина")
	}
	timer := sub.Timer
	if action == "start" {
		if !inReview || timer != nil {
			return ErrState
		}
		timer = &ReviewTimer{Status: "running", RunningSince: &at, Events: []TimerEvent{}}
	} else {
		if timer == nil {
			return ErrState
		}
		copy := *timer
		copy.Events = append([]TimerEvent{}, timer.Events...)
		timer = &copy
	}
	before := timer.Elapsed(at)
	switch action {
	case "start":
	case "pause", "finish":
		if !inReview || (timer.Status != "running" && !(action == "finish" && timer.Status == "paused")) {
			return ErrState
		}
		timer.Seconds, timer.RunningSince = before, nil
		timer.Status = "paused"
		if action == "finish" {
			timer.Status = "completed"
		}
	case "resume":
		if !inReview || timer.Status != "paused" {
			return ErrState
		}
		timer.RunningSince, timer.Status = &at, "running"
	case "adjust":
		// A finished review may still be corrected, but its clock cannot restart.
		timer.Seconds = *seconds
		if timer.Status == "running" {
			timer.RunningSince = &at
		}
	default:
		return Invalid("action должен быть start, pause, resume, finish или adjust")
	}
	timer.Events = append(timer.Events, TimerEvent{Action: action, Author: actor, At: at, BeforeSeconds: before, AfterSeconds: timer.Elapsed(at), Reason: reason})
	sub.Timer = timer
	if sub.Review != nil {
		minutes := TimerMinutes(timer.Elapsed(at))
		sub.Review.Minutes = &minutes
	}
	return nil
}

// Existing analytics records whole minutes. Round up once, after summing active seconds.
func TimerMinutes(seconds int64) int {
	if seconds < 0 {
		return 0
	}
	if seconds > 86400 {
		seconds = 86400
	}
	return int((seconds + 59) / 60)
}
