package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestTaskVersionCaptureAndWholeRestore(t *testing.T) {
	w := setup(t)
	ctx := t.Context()
	tpl, err := w.db.Template(ctx, "mentor", "shaft-1")
	if err != nil {
		t.Fatal(err)
	}
	trainee, err := w.db.Trainee(ctx, "mentor", "trainee")
	if err != nil {
		t.Fatal(err)
	}
	task, err := mentor.NewTask("History test", "Original", tpl, mentor.User{Login: "mentor", Name: "Наставник", Role: mentor.Mentor}, trainee, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	task.Stages[0].FeedbackDraft = "private feedback marker"
	if err = w.db.Create(ctx, task); err != nil {
		t.Fatalf("create with version trigger: %+v", err)
	}
	base := apiPrefix + "/tasks/" + task.ID
	private := w.request("GET", base+"/history/1", w.traineeToken, nil, 200, nil)
	if bytes.Contains(private, []byte("private feedback marker")) {
		t.Fatal("snapshot leaked mentor feedback")
	}
	w.mutate(task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"material": "Сталь 45"}})
	saved := task.Version
	var original mentor.TaskVersion
	w.request("GET", fmt.Sprintf("%s/history/%d", base, saved), w.mentorToken, nil, 200, &original)
	w.mutate(task, "POST", "check", w.traineeToken, nil)
	w.mutate(task, "POST", "submit", w.traineeToken, nil)
	w.review(task, mentor.Accepted, "Reviewed", false)
	before := task.Version
	var restored mentor.Task
	w.request("POST", base+"/restore", w.mentorToken, map[string]any{"version": before, "source_version": saved, "reason": "Проверка отката"}, 200, &restored)
	if restored.Version != before+1 || restored.RestoredFrom != saved || restored.RestoredAt == nil || restored.Stages[0].Status != mentor.Working || len(restored.Stages[0].Submissions) != 0 || restored.Stages[0].Draft.Fields["material"] != "Сталь 45" {
		t.Fatalf("wrong restored state: %+v", restored)
	}
	var history []mentor.TaskVersion
	w.request("GET", base+"/history?limit=100", w.mentorToken, nil, 200, &history)
	if len(history) != int(restored.Version) || history[0].RestoredFrom == nil || *history[0].RestoredFrom != saved || history[0].Actor != "mentor" {
		t.Fatal(history)
	}
	var unchanged mentor.TaskVersion
	w.request("GET", fmt.Sprintf("%s/history/%d", base, saved), w.mentorToken, nil, 200, &unchanged)
	if !reflect.DeepEqual(original, unchanged) {
		t.Fatal("snapshot was modified")
	}
	var future mentor.TaskVersion
	w.request("GET", fmt.Sprintf("%s/history/%d", base, before), w.mentorToken, nil, 200, &future)
	if future.Task.Stages[0].Status != mentor.Accepted {
		t.Fatal("accepted history disappeared")
	}
	w.request("POST", base+"/restore", w.traineeToken, map[string]any{"version": restored.Version, "source_version": saved, "reason": "forbidden"}, 403, nil)
	w.request("POST", base+"/restore", w.mentorToken, map[string]any{"version": before, "source_version": saved, "reason": "stale"}, 409, nil)
	w.request("POST", base+"/restore", w.mentorToken, map[string]any{"version": restored.Version, "source_version": saved, "reason": " "}, 422, nil)
	w.request("POST", base+"/restore", w.mentorToken, map[string]any{"version": restored.Version, "source_version": restored.Version, "reason": "current"}, 422, nil)
	w.request("GET", base+"/history?before=0", w.mentorToken, nil, 422, nil)
	var page []mentor.TaskVersion
	w.request("GET", fmt.Sprintf("%s/history?limit=2&before=%d", base, restored.Version), w.mentorToken, nil, 200, &page)
	if len(page) != 2 || page[0].Version >= restored.Version {
		t.Fatal(page)
	}
	// Restore again, including forward to a previously superseded accepted state.
	w.request("POST", base+"/restore", w.mentorToken, map[string]any{"version": restored.Version, "source_version": before, "reason": "Вернуть принятое состояние"}, 200, &restored)
	if restored.Stages[0].Status != mentor.Accepted {
		t.Fatal("could not restore forward through archived history")
	}
	if err = w.db.Init(ctx, "testing-mentor", "testing-trainee"); err != nil {
		t.Fatal(err)
	}
	w.request("GET", base+"/history?limit=100", w.mentorToken, nil, 200, &history)
	if len(history) != int(restored.Version) {
		t.Fatal("history lost after init", len(history))
	}
}

func TestTaskRestoreKeepsDocumentArchiveAndAuthorization(t *testing.T) {
	w := setup(t)
	ctx := t.Context()
	task := w.assign("shaft-1")
	base := apiPrefix + "/tasks/" + task.ID
	saved := task.Version
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("version", fmt.Sprint(task.Version))
	_ = form.WriteField("revision", "A")
	file, _ := form.CreateFormFile("file", "drawing.txt")
	_, _ = file.Write([]byte("original bytes"))
	_ = form.Close()
	upload := func() {
		req := httptest.NewRequest("POST", base+"/files", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("X-CSRF-Protection", "1")
		req.AddCookie(&http.Cookie{Name: accessCookie, Value: w.mentorToken})
		rr := httptest.NewRecorder()
		w.handler.ServeHTTP(rr, req)
		if rr.Code != 200 {
			t.Fatal(rr.Code, rr.Body.String())
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &task); err != nil {
			t.Fatal(err)
		}
	}
	upload()
	fileID := task.Documents[0].ID
	var restored mentor.Task
	w.request("POST", base+"/restore", w.mentorToken, map[string]any{"version": task.Version, "source_version": saved, "reason": "До загрузки документа"}, 200, &restored)
	if len(restored.Documents) != 0 {
		t.Fatal("document still active")
	}
	var archive struct {
		Items  []mentor.Document
		Active []string `json:"active_ids"`
	}
	w.request("GET", base+"/document-history", w.traineeToken, nil, 200, &archive)
	if len(archive.Items) != 1 || len(archive.Active) != 0 {
		t.Fatal(archive)
	}
	raw := w.request("GET", base+"/files/"+fileID, w.traineeToken, nil, 200, nil)
	if string(raw) != "original bytes" {
		t.Fatal("archived bytes changed")
	}
	if err := w.db.CreateMentor(ctx, "second", "Second", "testing-second"); err != nil {
		t.Fatal(err)
	}
	other := w.login("second")
	w.request("GET", base+"/history", other, nil, 404, nil)
	w.request("GET", base+"/document-history", other, nil, 404, nil)
	w.request("GET", base+"/files/"+fileID, other, nil, 404, nil)
	if _, err := w.db.AssignMentor(ctx, "trainee", "second"); err != nil {
		t.Fatal(err)
	}
	w.request("GET", base+"/history", w.mentorToken, nil, 404, nil)
	w.request("GET", base, other, nil, 200, &restored)
	var after mentor.Task
	w.request("POST", base+"/restore", other, map[string]any{"version": restored.Version, "source_version": saved, "reason": "Историческое состояние после передачи"}, 200, &after)
	if after.Mentor.Login != "second" {
		t.Fatal("restored old authorization")
	}
}

func TestTaskRestorePausesHistoricalClock(t *testing.T) {
	w := setup(t)
	ctx := t.Context()
	task := w.assign("shaft-1")
	w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"material": "Сталь 45"}})
	w.mutate(&task, "POST", "check", w.traineeToken, nil)
	w.mutate(&task, "POST", "submit", w.traineeToken, nil)
	raw, err := w.db.Task(ctx, "mentor", task.ID)
	if err != nil {
		t.Fatal(err)
	}
	sub := raw.Stages[0].Submissions[0].ID
	since := time.Now().Add(-5 * time.Second)
	raw.ReviewTimers = map[string]*mentor.ReviewTimer{sub: {Status: "running", Seconds: 37, RunningSince: &since, Events: []mentor.TimerEvent{}}}
	if err = w.db.Save(ctx, raw, nil); err != nil {
		t.Fatal(err)
	}
	snapshot, err := w.db.TaskVersion(ctx, "mentor", task.ID, raw.Version)
	if err != nil {
		t.Fatal(err)
	}
	frozen := snapshot.Task.ReviewTimers[sub].Elapsed(snapshot.RecordedAt)
	task = *raw
	decisions := map[string]string{}
	for _, f := range task.Current().Latest().Check.Findings {
		decisions[f.ID] = "dismiss"
	}
	w.mutate(&task, "POST", "review", w.mentorToken, map[string]any{"decision": mentor.Accepted, "comment": "Review", "findings": decisions})
	restored, err := w.db.RestoreTask(ctx, mentor.User{Login: "mentor", Role: mentor.Mentor}, task.ID, task.Version, snapshot.Version, "Вернуть проверку")
	if err != nil {
		t.Fatal(err)
	}
	timer := restored.ReviewTimers[sub]
	if timer.Status != "paused" || timer.RunningSince != nil || timer.Elapsed(time.Now().Add(time.Hour)) != frozen {
		t.Fatalf("clock charged absent time: %+v frozen=%d", timer, frozen)
	}
	var notifications []mentor.Notification
	w.request("GET", apiPrefix+"/notifications", w.traineeToken, nil, 200, &notifications)
	if notifications[0].Kind != "restored" {
		t.Fatal("restore event missing", notifications)
	}
}
