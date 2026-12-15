package api

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
)

func (w *webTest) personalKey(session string, revoke bool, status int) string {
	w.Helper()
	path := apiPrefix + "/me/mcp-token"
	if revoke {
		path += "/revoke"
	}
	req := httptest.NewRequest("POST", path, nil)
	webCredentials(req, session)
	rr := httptest.NewRecorder()
	w.handler.ServeHTTP(rr, req)
	if rr.Code != status {
		w.Fatalf("MCP key status %d, want %d", rr.Code, status)
	}
	if status != 201 {
		return ""
	}
	var data struct {
		Token   string    `json:"token"`
		Expires time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &data); err != nil || !strings.HasPrefix(data.Token, "sc_mcp_") || len(data.Token) != 71 || time.Until(data.Expires) < 29*24*time.Hour || time.Until(data.Expires) > 30*24*time.Hour {
		w.Fatal("invalid personal key or lifetime")
	}
	return data.Token
}

func (w *webTest) callAs(key, name string, args map[string]any, success bool) string {
	w.Helper()
	var reply struct {
		Result *struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
		Error json.RawMessage `json:"error"`
	}
	w.request("POST", "/mcp", key, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}}, 200, &reply)
	if !success && (reply.Error != nil || (reply.Result != nil && reply.Result.IsError)) {
		return ""
	}
	if !success || reply.Result == nil || reply.Result.IsError || len(reply.Result.Content) == 0 {
		w.Fatalf("%s: unexpected result %+v, error %s", name, reply.Result, reply.Error)
	}
	return reply.Result.Content[0].Text
}

func TestMCPPersonalKeys(t *testing.T) {
	w := setup(t)
	w.personalKey(w.traineeToken, false, 403)
	w.personalKey(w.traineeToken, true, 403)
	old := w.personalKey(w.mentorToken, false, 201)
	key := w.personalKey(w.mentorToken, false, 201)
	w.request("POST", "/mcp", old, nil, 401, nil)
	w.request("GET", apiPrefix+"/me", key, nil, 401, nil)
	w.request("POST", "/mcp", w.mentorToken, nil, 401, nil)
	w.request("POST", "/mcp", "", nil, 401, nil)
	w.request("POST", "/mcp", w.traineeToken, nil, 401, nil)
	w.handler = New(Config{Store: w.db, Signer: testSigner(t), MCPEnabled: true})
	w.request("POST", "/mcp", testMCP, nil, 401, nil)
	w.callAs(key, "get_progress", map[string]any{}, true)
	w.personalKey(w.mentorToken, true, 204)
	w.personalKey(w.mentorToken, true, 204)
	w.request("POST", "/mcp", key, nil, 401, nil)
	key = w.personalKey(w.mentorToken, false, 201)
	if err := w.db.Init(t.Context(), "changed-mentor-credential", "testing-trainee"); err != nil {
		t.Fatal(err)
	}
	w.request("POST", "/mcp", key, nil, 401, nil)
}

func TestMCPMentorGroupsAndAssignments(t *testing.T) {
	w := setup(t)
	ctx := t.Context()
	if err := w.db.CreateMentor(ctx, "second", "Другой наставник", "testing-second"); err != nil {
		t.Fatal(err)
	}
	if err := w.db.CreateMentor(ctx, "second", "Дубль", "other-password"); !errors.Is(err, workflow.ErrLoginTaken) {
		t.Fatal("duplicate account")
	}
	second := w.login("second")
	w.request("POST", apiPrefix+"/trainees", second, map[string]string{"login": "student2", "name": "Стажёр 2", "password": "testing-student2"}, 201, nil)
	a, b := w.personalKey(w.mentorToken, false, 201), w.personalKey(second, false, 201)
	for key, want := range map[string]int{testMCP: 10, a: 24, b: 24} {
		var resp struct {
			Result struct {
				Tools []struct {
					Name        string
					Annotations struct {
						ReadOnly bool `json:"readOnlyHint"`
					}
				}
			}
		}
		w.request("POST", "/mcp", key, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": map[string]any{}}, 200, &resp)
		if len(resp.Result.Tools) != want {
			t.Fatalf("expected %d tools, got %d", want, len(resp.Result.Tools))
		}
		for _, tool := range resp.Result.Tools {
			write := tool.Name == "save_feedback" || tool.Name == "create_task" || tool.Name == "update_learning_plan"
			if tool.Annotations.ReadOnly == write {
				t.Fatalf("wrong annotation %s", tool.Name)
			}
		}
	}
	empty := map[string]any{}
	if !strings.Contains(w.callAs(b, "list_templates", empty, true), "shaft-1") {
		t.Fatal("missing template")
	}
	args := map[string]any{"trainee": "student2", "template_id": "shaft-1", "title": "Работа второй группы", "request_id": "case-001"}
	w.callAs(testMCP, "create_task", args, false)
	w.callAs(a, "create_task", args, false)
	var task mentor.Progress
	if err := json.Unmarshal([]byte(w.callAs(b, "create_task", args, true)), &task); err != nil || task.ID == "" {
		t.Fatal("assignment")
	}
	w.callAs(b, "create_task", args, true)
	args["title"] = "Иное задание"
	w.callAs(b, "create_task", args, false)
	var workload mentor.WorkloadAnalytics
	if err := json.Unmarshal([]byte(w.callAs(b, "get_mentor_workload", empty, true)), &workload); err != nil || workload.Totals.Tasks != 1 {
		t.Fatal("duplicate task on retry")
	}
	if strings.Contains(w.callAs(a, "get_progress", empty, true), task.ID) {
		t.Fatal("other group in dashboard")
	}
	w.callAs(b, "get_task", map[string]any{"task_id": task.ID}, true)
	for _, name := range []string{"get_task", "get_drawing", "get_submission", "get_submission_image", "compare_versions", "save_feedback"} {
		input := map[string]any{"task_id": task.ID}
		switch name {
		case "get_submission", "compare_versions", "save_feedback":
			input["stage_id"] = "requirements"
		case "get_submission_image":
			input["file_id"] = "image"
		}
		if name == "save_feedback" {
			input["version"] = 1
			input["text"] = "Пример"
			input["submission_id"] = "demo"
		}
		w.callAs(a, name, input, false)
	}
	plan := map[string]any{"trainee": "student2", "goal": "Освоить чтение чертежей", "version": 0, "task_ids": []string{task.ID}}
	w.callAs(a, "update_learning_plan", plan, false)
	w.callAs(b, "update_learning_plan", plan, true)
	w.callAs(b, "update_learning_plan", plan, false)
	for _, name := range []string{"get_learning_path", "get_competencies", "get_recurring_errors", "get_recommendations"} {
		input := map[string]any{"trainee": "student2"}
		w.callAs(a, name, input, false)
		data := w.callAs(b, name, input, true)
		if !strings.Contains(data, "student2") || (name == "get_learning_path" && !strings.Contains(data, "Освоить")) {
			t.Fatalf("wrong profile: %s", name)
		}
	}
	w.request("POST", apiPrefix+"/knowledge", second, mentor.KnowledgeInput{Title: "Допуски", Content: "Маркер группы", Sources: []mentor.KnowledgeSource{{Title: "Методика", Reference: "Пункт 1"}}}, 201, nil)
	query := map[string]any{"query": "Допуски"}
	if strings.Contains(w.callAs(a, "search_knowledge", query, true), "Маркер") || !strings.Contains(w.callAs(b, "search_knowledge", query, true), "Маркер") {
		t.Fatal("knowledge group isolation")
	}
	w.personalKey(second, true, 204)
	w.request("POST", "/mcp", b, nil, 401, nil)
	w.callAs(a, "get_progress", empty, true)
}

func TestMCPSubmittedVersionsAndErrors(t *testing.T) {
	w := setup(t)
	key := w.personalKey(w.mentorToken, false, 201)
	task := w.assign("shaft-1")
	for _, material := range []string{"Ст3", "Сталь 20"} {
		w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"material": material}})
		w.mutate(&task, "POST", "check", w.traineeToken, nil)
		w.mutate(&task, "POST", "submit", w.traineeToken, nil)
		w.review(&task, mentor.Changes, "Сверьте марку стали", false)
	}
	data := w.callAs(key, "compare_versions", map[string]any{"task_id": task.ID, "stage_id": "requirements"}, true)
	var diff versionComparison
	if err := json.Unmarshal([]byte(data), &diff); err != nil || len(diff.FieldChanges) != 1 || *diff.FieldChanges[0].After != "Сталь 20" || diff.From.Submission.Review.Comment != "Сверьте марку стали" {
		t.Fatal("comparison")
	}
	errors := w.callAs(key, "get_recurring_errors", map[string]any{"trainee": "trainee"}, true)
	if !strings.Contains(errors, "material") {
		t.Fatal("missing repeated error")
	}
}
