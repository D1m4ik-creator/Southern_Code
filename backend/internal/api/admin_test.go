package api

import (
	"bytes"
	"testing"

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
