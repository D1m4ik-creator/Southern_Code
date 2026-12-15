package api

import (
	"bytes"
	"reflect"
	"testing"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func TestAdminLifecycle(t *testing.T) {
	w := setup(t)
	ctx := t.Context()
	init := func(login string) error {
		return w.db.InitWithAdmin(ctx, login, "testing-admin", "testing-mentor", "testing-trainee")
	}
	if err := init(""); err != nil {
		t.Fatal(err)
	}
	token := w.login("admin")
	if err := init("admin"); err != nil {
		t.Fatal(err)
	}
	if init("other") == nil {
		t.Fatal("admin login changed")
	}
	const users = apiPrefix + "/admin/users"
	const assign = apiPrefix + "/admin/trainees/trainee/mentor"
	for _, who := range []string{w.mentorToken, w.traineeToken} {
		w.request("GET", users, who, nil, 403, nil)
		w.request("PUT", assign, who, map[string]string{"mentor": "mentor"}, 403, nil)
	}
	w.request("GET", apiPrefix+"/tasks", token, nil, 403, nil)
	var list []mentor.Account
	data := w.request("GET", users, token, nil, 200, &list)
	if len(list) != 3 || bytes.Contains(data, []byte("password")) {
		t.Fatal("directory")
	}
	input := map[string]string{"login": "second", "name": "Second", "role": "mentor", "password": "testing-second"}
	w.request("POST", users, token, input, 201, nil)
	w.request("POST", users, token, input, 409, nil)
	second := w.login("second")
	input["login"] = "student"
	input["role"] = "trainee"
	input["password"] = "testing-student"
	input["supervisor"] = "second"
	w.request("POST", users, token, input, 201, nil)
	old := w.login("student")
	w.request("PATCH", users+"/student", token, map[string]string{"password": "another-password", "name": "New"}, 200, nil)
	w.request("GET", apiPrefix+"/me", old, nil, 401, nil)
	w.request("PATCH", users+"/admin", token, map[string]string{"name": "New"}, 403, nil)
	w.request("PATCH", users+"/mentor", token, map[string]string{"password": "another-password"}, 422, nil)
	task := w.assign("shaft-1")
	if err := w.db.SavePlan(ctx, "mentor", "trainee", mentor.Plan{Goal: "Goal", TaskIDs: []string{task.ID}}); err != nil {
		t.Fatal(err)
	}
	w.request("PUT", assign, token, map[string]string{"mentor": "student"}, 404, nil)
	for range 2 {
		w.request("PUT", assign, token, map[string]string{"mentor": "second"}, 200, nil)
	}
	path := apiPrefix + "/tasks/" + task.ID
	w.request("GET", path, w.mentorToken, nil, 404, nil)
	var after mentor.Task
	w.request("GET", path, second, nil, 200, &after)
	if after.Mentor.Login != "second" || after.Version != task.Version+1 {
		t.Fatal("task transfer")
	}
	plan, err := w.db.Plan(ctx, "trainee")
	if err != nil || plan.Version != 2 || plan.Goal != "Goal" {
		t.Fatal("plan transfer", err)
	}
}

func TestMentorTransferPreservesLearningAndSeparatesWorkload(t *testing.T) {
	w := setup(t)
	ctx := t.Context()
	task := w.assign("shaft-1")
	for _, decision := range []string{mentor.Changes, mentor.Accepted} {
		w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"material": "Ст3"}})
		w.mutate(&task, "POST", "check", w.traineeToken, nil)
		w.mutate(&task, "POST", "submit", w.traineeToken, nil)
		w.review(&task, decision, "Review", false)
	}
	before := mentor.TraineeLearning([]mentor.Task{task}, "trainee")
	accepted := 0
	for _, c := range before.Competencies {
		accepted += c.Accepted
	}
	if accepted != 1 {
		t.Fatal("empty fixture")
	}
	// Also cover persisted legacy decisions that predate assigned_mentor.
	stored, err := w.db.Task(ctx, "mentor", task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for i := range stored.Stages[0].Submissions {
		stored.Stages[0].Submissions[i].Review.AssignedMentor = ""
	}
	if err := w.db.Save(ctx, stored, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.db.CreateMentor(ctx, "second", "Second", "testing-second"); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"second", "mentor", "second"} {
		if _, err := w.db.AssignMentor(ctx, "trainee", target); err != nil {
			t.Fatal(err)
		}
	}
	after, err := w.db.Task(ctx, "second", task.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := mentor.TraineeLearning([]mentor.Task{*after}, "trainee")
	if !reflect.DeepEqual(before, got) {
		t.Fatalf("learning changed: before=%+v after=%+v", before, got)
	}
	metrics := mentor.MentorWorkload([]mentor.Task{*after}, time.Now()).Totals
	if metrics.Reviews != 0 || metrics.ReviewMinutes != 0 || metrics.Returns != 0 {
		t.Fatal("new mentor inherited old work", metrics)
	}
	if _, err := w.db.Task(ctx, "mentor", task.ID); err == nil {
		t.Fatal("previous mentor retained access")
	}
}
