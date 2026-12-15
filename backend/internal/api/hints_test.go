package api

import (
	"strings"
	"testing"
)

func TestHintSequenceAndConnector(t *testing.T) {
	w := setup(t)
	task := w.assign("shaft-1")
	url := stageURL(&task) + "/hints"
	request := func(code int) {
		w.request("POST", url, w.traineeToken, map[string]any{"field": "contact", "version": task.Version}, code, nil)
	}
	w.request("POST", url, w.mentorToken, map[string]any{"field": "contact", "version": task.Version}, 403, nil)
	next := func() { w.mutate(&task, "POST", "hints", w.traineeToken, map[string]any{"field": "contact"}) }
	next()
	next()
	request(422)
	w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"contact": "60%"}})
	next()
	hints := task.Current().Hints["contact"]
	if len(hints) != 3 || hints[0].Reference != "" || hints[1].Reference == "" || strings.Contains(hints[2].Text, "80") {
		t.Fatal(hints)
	}
	request(409)
	w.mutate(&task, "POST", "check", w.traineeToken, nil)
	w.mutate(&task, "POST", "submit", w.traineeToken, nil)
	if len(task.Current().Hints) != 0 {
		t.Fatal("hints not reset")
	}
	key := w.personalKey(w.mentorToken, false, 201)
	empty := map[string]any{}
	for _, name := range []string{"get_review_queue", "get_notifications"} {
		w.callAs(testMCP, name, empty, false)
		if !strings.Contains(w.callAs(key, name, empty, true), task.ID) {
			t.Fatal(name)
		}
	}
	sub := task.Current().Latest()
	args := map[string]any{"task_id": task.ID, "stage_id": task.Current().ID, "submission_id": sub.ID}
	if !strings.Contains(w.callAs(key, "get_review_evidence", args, true), "contact") {
		t.Fatal("missing finding")
	}
	args["submission_id"] = "unknown"
	w.callAs(key, "get_review_evidence", args, false)
	w.callAs(key, "locate_drawing", map[string]any{"task_id": task.ID, "file_id": "missing", "page": 1, "query": "contact"}, false)
	w.mutate(&task, "POST", "submissions/"+sub.ID+"/timer", w.mentorToken, map[string]any{"action": "start"})
	if strings.Contains(w.callAs(key, "get_task", map[string]any{"task_id": task.ID}, true), "review_timers") {
		t.Fatal("exposed timer")
	}
}
