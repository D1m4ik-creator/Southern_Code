package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/assistant"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/auth"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/catalog"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/gigachat"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/store"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
	"github.com/jackc/pgx/v5"
)

const apiPrefix = "/api/v1"
const testMCP = "connector-test-only-authentication-token"

type webTest struct {
	*testing.T
	handler      http.Handler
	mentorToken  string
	traineeToken string
	db           *store.Store
	library      *catalog.Catalog
}

func setup(t *testing.T) *webTest {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("use scripts/test.ps1 for the isolated PostgreSQL integration suite")
	}
	address, err := url.Parse(raw)
	if err != nil || address.Path != "/southern_test" || address.Hostname() != "127.0.0.1" {
		t.Fatal("expected a disposable local southern_test database")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	schema := pgx.Identifier{"test_" + mentor.ID()}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		defer admin.Close(cleanup)
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	q := address.Query()
	q.Set("search_path", strings.Trim(schema, `"`))
	address.RawQuery = q.Encode()
	db, err := store.Open(ctx, address.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := db.Init(ctx, "testing-mentor", "testing-trainee"); err != nil {
		t.Fatal(err)
	}
	lib, err := catalog.Load("")
	if err != nil {
		t.Fatal(err)
	}
	w := &webTest{T: t, db: db, library: lib}
	w.configure(nil)
	w.mentorToken = w.login("mentor")
	w.traineeToken = w.login("trainee")
	return w
}

func (w *webTest) configure(model assistant.Model) {
	w.handler = New(Config{Store: w.db, Signer: testSigner(w.T), Assistant: assistant.Engine{Model: model, Catalog: w.library}, MCPToken: testMCP, Origins: []string{"http://localhost:5173"}})
}

func testSigner(t *testing.T) *auth.Signer {
	t.Helper()
	s, err := auth.New(strings.Repeat("12", 32), strings.Repeat("34", 32))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func webCredentials(req *http.Request, token string) {
	req.Header.Set(csrfHeader, "1")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: accessCookie, Value: token})
	}
}

func (w *webTest) request(method, path, token string, body any, status int, out any) []byte {
	w.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		w.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if path == "/mcp" && token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		webCredentials(req, token)
	}
	rr := httptest.NewRecorder()
	w.handler.ServeHTTP(rr, req)
	if rr.Code != status {
		w.Fatalf("%s %s: got %d instead of %d: %.400s", method, path, rr.Code, status, rr.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(rr.Body.Bytes(), out); err != nil {
			w.Fatalf("decode %s: %v", path, err)
		}
	}
	return rr.Body.Bytes()
}

func (w *webTest) login(login string) string {
	w.Helper()
	return w.browserLogin(login).access
}

func (w *webTest) assign(template string) mentor.Task {
	w.Helper()
	var task mentor.Task
	w.request("POST", apiPrefix+"/tasks", w.mentorToken, map[string]string{
		"title": "Учебная работа", "trainee": "trainee", "template_id": template}, 201, &task)
	if task.Version != 1 || task.Current() == nil {
		w.Fatal("initial task state")
	}
	return task
}

func stageURL(t *mentor.Task) string {
	return apiPrefix + "/tasks/" + t.ID + "/stages/" + t.Current().ID
}

func (w *webTest) mutate(t *mentor.Task, method, action, auth string, in map[string]any) {
	w.Helper()
	if in == nil {
		in = map[string]any{}
	}
	in["version"] = t.Version
	var next mentor.Task
	w.request(method, stageURL(t)+"/"+action, auth, in, 200, &next)
	if next.Version != t.Version+1 {
		w.Fatal("incorrect task version")
	}
	*t = next
}

func (w *webTest) review(t *mentor.Task, decision, comment string, fromMCP bool) {
	w.Helper()
	decisions := map[string]string{}
	for _, finding := range t.Current().Latest().Check.Findings {
		decisions[finding.ID] = "confirm"
		if decision == mentor.Accepted {
			decisions[finding.ID] = "dismiss"
		}
	}
	w.mutate(t, "POST", "review", w.mentorToken, map[string]any{"decision": decision, "comment": comment, "use_feedback": fromMCP, "findings": decisions, "minutes": 2})
}

func (w *webTest) rpc(method string, params any) map[string]any {
	w.Helper()
	var response struct {
		Result map[string]any `json:"result"`
		Error  any            `json:"error"`
	}
	w.request("POST", "/mcp", testMCP, map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}, 200, &response)
	if response.Error != nil || response.Result == nil {
		w.Fatalf("RPC failed: %v", response.Error)
	}
	return response.Result
}
func (w *webTest) tool(name string, arguments map[string]any) map[string]any {
	w.Helper()
	return w.rpc("tools/call", map[string]any{"name": name, "arguments": arguments})
}

func TestPlatformIntegration(t *testing.T) {
	w := setup(t)
	mentorToken, traineeToken := w.mentorToken, w.traineeToken
	w.request("GET", "/healthz", "", nil, 200, nil)
	w.request("GET", apiPrefix+"/dashboard", "", nil, 401, nil)
	preflight := httptest.NewRequest("OPTIONS", apiPrefix+"/tasks", nil)
	preflight.Header.Set("Origin", "http://localhost:5173")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	cors := httptest.NewRecorder()
	w.handler.ServeHTTP(cors, preflight)
	if cors.Code != 204 || cors.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatal("configured frontend origin cannot reach API")
	}
	wrongPassword := w.request("POST", apiPrefix+"/auth/login", "", map[string]string{"login": "mentor", "password": "wrong"}, 401, nil)
	unknownLogin := w.request("POST", apiPrefix+"/auth/login", "", map[string]string{"login": "unknown", "password": "wrong"}, 401, nil)
	if !bytes.Equal(wrongPassword, unknownLogin) {
		t.Fatal("login response leaks account existence")
	}
	w.request("POST", apiPrefix+"/tasks", traineeToken, nil, 403, nil)
	w.request("POST", apiPrefix+"/trainees", mentorToken, map[string]string{"login": "other", "name": "Второй", "password": "testing-other"}, 201, nil)
	other := w.login("other")
	task := w.assign("shaft-1")
	path := apiPrefix + "/tasks/" + task.ID
	w.request("GET", path, other, nil, 404, nil)
	w.request("POST", apiPrefix+"/messages/trainee", other, map[string]string{"text": "x"}, 404, nil)
	w.request("POST", apiPrefix+"/messages/mentor", traineeToken, map[string]string{"text": "Нужна помощь"}, 201, nil)
	var messages []workflow.Message
	w.request("GET", apiPrefix+"/messages/trainee", mentorToken, nil, 200, &messages)
	if len(messages) != 1 || messages[0].Text != "Нужна помощь" {
		t.Fatal("direct message missing")
	}
	w.request("GET", apiPrefix+"/messages/trainee?after="+fmt.Sprint(messages[0].ID), mentorToken, nil, 200, &messages)
	if len(messages) != 0 {
		t.Fatal("message cursor")
	}
	w.request("POST", stageURL(&task)+"/submit", traineeToken, revision{task.Version}, 409, nil)
	w.request("PUT", stageURL(&task)+"/draft", mentorToken, nil, 403, nil)
	w.mutate(&task, "PUT", "help", traineeToken, map[string]any{"text": "Какой стандарт?"})
	w.mutate(&task, "POST", "comments", mentorToken, map[string]any{"text": "Проверьте основную надпись."})
	w.request("POST", stageURL(&task)+"/chat", traineeToken, map[string]string{"question": "Какая сталь?", "document_id": "material"}, 201, nil)
	var turns []mentor.Turn
	w.request("GET", stageURL(&task)+"/chat", mentorToken, nil, 200, &turns)
	if len(turns) != 0 {
		t.Error("private history leaked")
	}
	w.request("GET", stageURL(&task)+"/chat", traineeToken, nil, 200, &turns)
	if len(turns) != 1 || !strings.Contains(turns[0].Answer, "38Х2МЮА") {
		t.Fatal("chat grounding lost")
	}
	w.mutate(&task, "PUT", "draft", traineeToken, map[string]any{"fields": map[string]string{"material": "Ст3"}})
	w.mutate(&task, "POST", "check", traineeToken, nil)
	w.mutate(&task, "POST", "submit", traineeToken, nil)
	w.request("POST", stageURL(&task)+"/review", traineeToken, nil, 403, nil)
	w.request("PUT", stageURL(&task)+"/draft", traineeToken, revision{task.Version}, 409, nil)
	var dash overview
	w.request("GET", apiPrefix+"/dashboard", mentorToken, nil, 200, &dash)
	if dash.AwaitingReview != 1 || len(dash.Trainees) != 2 || dash.Tasks[0].PendingFindings == 0 {
		t.Fatal("review queue")
	}
	w.request("POST", "/mcp", mentorToken, nil, 401, nil)
	w.request("GET", path, testMCP, nil, 401, nil)
	init := w.rpc("initialize", map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "test", "version": "1"}})
	if init["serverInfo"] == nil {
		t.Fatal("MCP initialize")
	}
	tools := w.rpc("tools/list", map[string]any{})["tools"].([]any)
	if len(tools) < 8 {
		t.Fatal("missing MCP tools")
	}
	for _, tool := range tools {
		name := tool.(map[string]any)["name"].(string)
		if strings.Contains(name, "approve") || strings.Contains(name, "review") {
			t.Error("unsafe connector permission")
		}
	}
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"get_progress", map[string]any{}}, {"get_task", map[string]any{"task_id": task.ID}},
		{"get_drawing", map[string]any{"task_id": task.ID}},
		{"get_submission", map[string]any{"task_id": task.ID, "stage_id": "requirements"}},
		{"get_equipment", map[string]any{"query": "NL635ZF"}}, {"search_tools", map[string]any{"query": "М10"}},
	} {
		result := w.tool(tc.name, tc.args)
		if result["isError"] == true || result["content"] == nil {
			t.Fatalf("%s: %v", tc.name, result)
		}
	}
	feedback := map[string]any{"task_id": task.ID, "stage_id": "requirements", "version": task.Version, "submission_id": task.Current().Latest().ID, "text": "Сверьте марку стали."}
	if result := w.tool("save_feedback", feedback); result["isError"] == true {
		t.Fatal(result)
	}
	if result := w.tool("save_feedback", feedback); result["isError"] != true {
		t.Fatal("revision conflict swallowed")
	}
	private := w.request("GET", path, traineeToken, nil, 200, nil)
	if bytes.Contains(private, []byte("Сверьте марку стали.")) {
		t.Error("MCP draft leak")
	}
	w.request("GET", path, mentorToken, nil, 200, &task)
	w.review(&task, mentor.Changes, "", true)
	if task.Current().Latest().Review.Comment != "Сверьте марку стали." {
		t.Fatal("missing published draft")
	}
	answers := []map[string]string{
		{"variant": "00", "material": "38Х2МЮА", "standard": "4543-71", "hardness": "25–30", "depth": ">0,35", "hv": ">850", "surfaces": "Ø45 h8, 8 сфер Ø23,5H6", "contact": "80"},
		{"type": "учебная заготовка", "material": "38Х2МЮА", "reason": "учебный пример", "allowances": "уточнить"},
		{"machine": "SOLEX NL635ZF", "length_mm": "350", "diameter_mm": "120", "tool": "запрос на уточнение", "reason": "нужен паспорт"},
		{"operations": "учебное описание, азотирование", "inspection": "прилегание 80%", "questions": "сверить методику"},
	}
	for _, fields := range answers {
		w.mutate(&task, "PUT", "draft", traineeToken, map[string]any{"fields": fields})
		w.mutate(&task, "POST", "check", traineeToken, nil)
		if task.Current().ID == "equipment" && !slices.ContainsFunc(task.Current().Check.Findings, func(f mentor.Finding) bool { return strings.Contains(f.Message, "15 и 1500") }) {
			t.Fatal("equipment contradiction missed")
		}
		w.mutate(&task, "POST", "submit", traineeToken, nil)
		w.review(&task, mentor.Accepted, "Проверено в рамках учебного задания.", false)
	}
	if p := task.Progress(); p.Status != mentor.Completed || p.Revisions != 5 || p.ReviewMinutes != 10 || p.Returns != 1 {
		t.Fatal(p)
	}
	exported := w.request("GET", path+"/export", mentorToken, nil, 200, nil)
	if !bytes.Contains(exported, []byte("Версия 2")) {
		t.Fatal("missing history")
	}
	w.request("POST", apiPrefix+"/auth/logout", traineeToken, nil, 204, nil)
	w.request("GET", apiPrefix+"/me", traineeToken, nil, 401, nil)
}

func TestConcurrentRevision(t *testing.T) {
	w := setup(t)
	task := w.assign("housing-1")
	path := stageURL(&task) + "/draft"
	var group sync.WaitGroup
	codes := make(chan int, 2)
	for _, grade := range []string{"ВЧ45", "ВЧ50"} {
		group.Go(func() {
			body := fmt.Sprintf(`{"version":1,"fields":{"material":"%s"}}`, grade)
			req := httptest.NewRequest("PUT", path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			webCredentials(req, w.traineeToken)
			rr := httptest.NewRecorder()
			w.handler.ServeHTTP(rr, req)
			codes <- rr.Code
		})
	}
	group.Wait()
	got := []int{<-codes, <-codes}
	slices.Sort(got)
	if !slices.Equal(got, []int{200, 409}) {
		t.Fatalf("concurrent saves: %v", got)
	}
}

type diagramModel struct{ received bool }

func (m *diagramModel) CompleteWithFiles(ctx context.Context, messages []gigachat.Message, files []gigachat.File) (string, error) {
	m.received = len(files) == 1 && files[0].ContentType == "image/png" && strings.Contains(messages[len(messages)-1].Content, "Обратная связь")
	return `{"summary":"Нужна проверка","findings":[{"field":"result","source":"step-1","message":"Проверьте возврат."}]}`, nil
}

func TestCustomAssignmentWithImage(t *testing.T) {
	w := setup(t)
	model := new(diagramModel)
	w.configure(model)
	var tpl mentor.Template
	w.request("POST", apiPrefix+"/templates", w.mentorToken, mentor.Template{Name: "Обучение", Department: "Поддержка", Steps: []mentor.StepSpec{
		{Title: "Схема", Instructions: "Приложите схему", Criteria: []string{"Обратная связь"}, RequireFile: true},
	}}, 201, &tpl)
	task := w.assign(tpl.ID)
	path := apiPrefix + "/tasks/" + task.ID + "/files"
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	writer.WriteField("version", "1")
	writer.WriteField("stage_id", "step-1")
	part, err := writer.CreateFormFile("file", "схема.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(part, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", path, &form)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	webCredentials(req, w.traineeToken)
	rr := httptest.NewRecorder()
	w.handler.ServeHTTP(rr, req)
	if rr.Code != 200 || json.NewDecoder(rr.Body).Decode(&task) != nil || len(task.Documents) != 1 {
		t.Fatalf("file %d %s", rr.Code, rr.Body.String())
	}
	data := w.request("GET", path+"/"+task.Documents[0].ID, w.mentorToken, nil, 200, nil)
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"result": "Новая схема"}, "attachments": []string{task.Documents[0].ID}})
	w.mutate(&task, "POST", "check", w.traineeToken, nil)
	if !model.received || task.Current().Check.Mode != "gigachat" {
		t.Fatal("image and criteria must reach model")
	}
	w.mutate(&task, "POST", "submit", w.traineeToken, nil)
	result := w.tool("get_submission_image", map[string]any{"task_id": task.ID, "file_id": task.Documents[0].ID})
	if result["isError"] == true {
		t.Fatal(result)
	}
	w.review(&task, mentor.Accepted, "По учебной схеме согласовано.", false)
	if task.Progress().Status != mentor.Completed {
		t.Error("diagram did not close")
	}
}
