package api

import (
	"fmt"
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func TestInboxAndQueue(t *testing.T) {
	w := setup(t)
	const inbox = apiPrefix + "/notifications"
	const queue = apiPrefix + "/review-queue"
	task := w.assign("shaft-1")
	var events []mentor.Notification
	var q []queueItem
	w.request("GET", queue, w.traineeToken, nil, 403, nil)
	w.request("GET", queue+"?kind=bad", w.mentorToken, nil, 422, nil)
	w.request("GET", inbox, w.traineeToken, nil, 200, &events)
	if len(events) != 1 || events[0].Kind != "assigned" || events[0].StageID != task.Current().ID {
		t.Fatal(events)
	}
	path := fmt.Sprintf("%s/%d/read", inbox, events[0].ID)
	w.request("PUT", path, w.mentorToken, nil, 404, nil)
	w.request("PUT", path, w.traineeToken, nil, 204, nil)
	w.request("GET", inbox, w.traineeToken, nil, 200, &events)
	if events[0].Read == nil {
		t.Fatal("unread")
	}
	w.mutate(&task, "PUT", "help", w.traineeToken, map[string]any{"text": "Как проверить?"})
	w.request("GET", queue+"?kind=help", w.mentorToken, nil, 200, &q)
	if len(q) != 1 || q[0].Help == "" {
		t.Fatal(q)
	}
	w.mutate(&task, "POST", "comments", w.mentorToken, map[string]any{"text": "Сверьте чертёж"})
	for i, material := range []string{"Ст3", "38Х2МЮА"} {
		w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"material": material}})
		w.mutate(&task, "POST", "check", w.traineeToken, nil)
		w.mutate(&task, "POST", "submit", w.traineeToken, nil)
		q = nil // Decode into fresh elements so omitted fields cannot retain the previous response.
		w.request("GET", queue, w.mentorToken, nil, 200, &q)
		if len(q) != 1 || q[0].Attempt != i+1 || q[0].Help != "" {
			t.Fatal(q)
		}
		if i == 0 {
			w.review(&task, mentor.Changes, "Уточнить", false)
			w.request("GET", queue+"?kind=changes_requested", w.mentorToken, nil, 200, &q)
			if len(q) != 1 || q[0].Previous != "Уточнить" {
				t.Fatal(q)
			}
		} else if q[0].Kind != "resubmitted" || len(q[0].Changed) != 1 || q[0].Previous != "Уточнить" {
			t.Fatal(q)
		}
	}
	w.review(&task, mentor.Accepted, "Проверено", false)
	w.request("GET", queue, w.mentorToken, nil, 200, &q)
	if len(q) != 0 {
		t.Fatal(q)
	}
	w.request("GET", inbox, w.traineeToken, nil, 200, &events)
	if len(events) != 4 || events[0].Kind != "accepted" || events[1].Kind != mentor.Changes || events[2].Kind != "comment" {
		t.Fatal(events)
	}
	w.request("GET", inbox+"?limit=1", w.mentorToken, nil, 200, &events)
	if len(events) != 1 || events[0].Kind != "resubmitted" {
		t.Fatal(events)
	}
	w.request("GET", fmt.Sprintf("%s?before=%d", inbox, events[0].ID), w.mentorToken, nil, 200, &events)
	if len(events) != 2 || events[0].Kind != "submitted" || events[1].Kind != "help" {
		t.Fatal(events)
	}
}
