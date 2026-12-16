// Package api exposes the mentoring workflow over JSON HTTP and MCP.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/assistant"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/auth"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
	"golang.org/x/time/rate"
)

type Config struct {
	OpenAPIPath string
	Store       Repository
	Signer      *auth.Signer
	Assistant   assistant.Engine
	DataDir     string
	MCPToken    string
	MCPEnabled  bool
	Origins     []string
}

type server struct {
	Config
	loginLimit *rate.Limiter
	aiLimit    *rate.Limiter
	aiSlots    chan struct{}
}
type endpoint func(http.ResponseWriter, *http.Request, mentor.User) error

func New(cfg Config) http.Handler {
	srv := &server{Config: cfg, loginLimit: rate.NewLimiter(3, 20), aiLimit: rate.NewLimiter(2, 12), aiSlots: make(chan struct{}, 2)}
	mux := http.NewServeMux()
	if cfg.OpenAPIPath != "" {
		registerDocs(mux, cfg.OpenAPIPath)
	}
	mux.HandleFunc("GET /healthz", srv.health)
	mux.HandleFunc("POST /api/v1/auth/login", srv.login)
	register := func(method, path string, h endpoint) {
		adminRoute := strings.HasPrefix(path, "/admin/")
		shared := path == "/me" || strings.HasPrefix(path, "/auth/")
		mux.HandleFunc(method+" /api/v1"+path, srv.requireSession(func(w http.ResponseWriter, r *http.Request, u mentor.User) error {
			if !shared && (u.Role == mentor.Admin) != adminRoute {
				return mentor.ErrForbidden
			}
			return h(w, r, u)
		}))
	}
	srv.taskHistoryRoutes(register)
	register("GET", "/me", srv.me)
	register("GET", "/admin/users", srv.accounts)
	register("POST", "/admin/users", srv.addAccount)
	register("PATCH", "/admin/users/{login}", srv.editAccount)
	register("PUT", "/admin/trainees/{login}/mentor", srv.assignMentor)
	if cfg.MCPEnabled || cfg.MCPToken != "" {
		mux.Handle("/mcp", srv.connector())
		register("POST", "/me/mcp-token", srv.rotateMCPToken)
	}
	register("POST", "/me/mcp-token/revoke", srv.revokeMCPToken)
	mux.HandleFunc("POST /api/v1/auth/refresh", srv.refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", srv.logout)
	register("POST", "/auth/logout-all", srv.logoutAll)
	register("GET", "/auth/sessions", srv.sessions)
	register("DELETE", "/auth/sessions/{id}", srv.revokeSession)
	register("GET", "/trainees", srv.trainees)
	register("POST", "/trainees", srv.createTrainee)
	register("GET", "/trainees/{login}/learning", srv.learning)
	register("PUT", "/trainees/{login}/plan", srv.setPlan)
	register("GET", "/analytics/workload", srv.workload)
	register("GET", "/knowledge", srv.knowledge)
	register("POST", "/knowledge", srv.createKnowledge)
	register("PUT", "/knowledge/{article}", srv.updateKnowledge)
	register("GET", "/templates", srv.templates)
	register("POST", "/templates", srv.createTemplate)
	register("GET", "/library", srv.library)
	register("GET", "/library/{name}", srv.resource)
	register("GET", "/catalog/{kind}", srv.search)
	register("GET", "/tasks", srv.tasks)
	register("POST", "/tasks", srv.createTask)
	register("GET", "/dashboard", srv.dashboard)
	register("GET", "/review-queue", srv.reviewQueue)
	srv.timerRoutes(register)
	srv.proofRoutes(register)
	srv.deadlineRoutes(register)
	srv.drawingRoutes(register)
	register("GET", "/notifications", srv.notifications)
	register("GET", "/notifications/summary", srv.notificationSummary)
	register("PUT", "/notifications/{id}/read", srv.readNotification)
	register("GET", "/tasks/{task}", srv.task)
	register("GET", "/tasks/{task}/export", srv.export)
	register("POST", "/tasks/{task}/report", srv.report)
	register("PUT", "/tasks/{task}/variant", srv.variant)
	register("POST", "/tasks/{task}/files", srv.upload)
	register("GET", "/tasks/{task}/files/{file}", srv.download)
	const stage = "/tasks/{task}/stages/{stage}"
	register("GET", stage+"/versions", srv.versions)
	register("PUT", stage+"/draft", srv.draft)
	register("POST", stage+"/check", srv.check)
	register("POST", stage+"/submit", srv.submit)
	register("POST", stage+"/review", srv.review)
	register("PUT", stage+"/help", srv.help)
	register("POST", stage+"/hints", srv.nextHint)
	register("POST", stage+"/comments", srv.comment)
	register("GET", stage+"/chat", srv.chatHistory)
	register("POST", stage+"/chat", srv.chat)
	register("GET", "/messages/{login}", srv.messages)
	register("GET", "/contacts", srv.contacts)
	register("POST", "/messages/{login}", srv.sendMessage)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasPrefix(r.URL.Path, "/api/") && !srv.allowREST(w, r) {
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("cannot write response")
	}
}

func fail(w http.ResponseWriter, status int, code, message string) {
	respond(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

var errLimit = errors.New("слишком много запросов, попробуйте позже")
var errBody = errors.New("ожидается один JSON-объект без неизвестных полей")
var errSize = errors.New("превышен допустимый размер данных")

func (srv *server) acquireModel() (release func(), err error) {
	if srv.Assistant.Model == nil {
		return func() {}, nil
	}
	select {
	case srv.aiSlots <- struct{}{}:
		release = func() { <-srv.aiSlots }
		if !srv.aiLimit.Allow() {
			release()
			return nil, errLimit
		}
		return release, nil
	default:
		return nil, errLimit
	}
}

func handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, workflow.ErrSession):
		fail(w, 401, "unauthorized", "сеанс истёк или недействителен")
	case errors.Is(err, workflow.ErrLogin):
		fail(w, 401, "unauthorized", err.Error())
	case errors.Is(err, mentor.ErrForbidden):
		fail(w, 403, "forbidden", err.Error())
	case errors.Is(err, mentor.ErrNotFound):
		fail(w, 404, "not_found", err.Error())
	case errors.Is(err, mentor.ErrConflict):
		fail(w, 409, "version_conflict", err.Error())
	case errors.Is(err, workflow.ErrLoginTaken):
		fail(w, 409, "login_taken", err.Error())
	case errors.Is(err, mentor.ErrState):
		fail(w, 409, "invalid_state", err.Error())
	case errors.Is(err, mentor.ErrInvalid):
		fail(w, 422, "validation", err.Error())
	case errors.Is(err, errBody):
		fail(w, 400, "bad_request", err.Error())
	case errors.Is(err, errSize):
		fail(w, 413, "too_large", err.Error())
	case errors.Is(err, assistant.ErrRateLimit):
		fail(w, 429, "rate_limited", err.Error())
	case errors.Is(err, errLimit):
		w.Header().Set("Retry-After", "2")
		fail(w, 429, "rate_limited", err.Error())
	case errors.Is(err, assistant.ErrProvider), errors.Is(err, assistant.ErrOutput):
		fail(w, 502, "ai_unavailable", err.Error())
	default:
		slog.Error("request failed", "category", fmt.Sprintf("%T", err))
		fail(w, 500, "internal", "внутренняя ошибка сервиса")
	}
}

func decode(r *http.Request, v any) error {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		return errBody
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 256<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return errSize
		}
		return errBody
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return errSize
		}
		return errBody
	}
	return nil
}

func (srv *server) health(w http.ResponseWriter, r *http.Request) {
	if err := srv.Store.Ping(r.Context()); err != nil {
		fail(w, 503, "unavailable", "база данных недоступна")
		return
	}
	respond(w, 200, map[string]string{"status": "ok", "assistant": srv.Assistant.Mode()})
}

func bearer(r *http.Request) string {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

func (srv *server) login(w http.ResponseWriter, r *http.Request) {
	if !srv.loginLimit.Allow() {
		handleError(w, errLimit)
		return
	}
	var in struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		handleError(w, err)
		return
	}
	if !mentor.ValidLogin(in.Login) || len(in.Password) > 72 {
		handleError(w, workflow.ErrLogin)
		return
	}
	u, err := srv.Store.Authenticate(r.Context(), in.Login, in.Password)
	if err != nil {
		handleError(w, err)
		return
	}
	if err := srv.startSession(w, r, u); err != nil {
		handleError(w, err)
	}
}

func (srv *server) me(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	respond(w, 200, u)
	return nil
}
func (srv *server) trainees(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	users, err := srv.Store.Trainees(r.Context(), u.Login)
	if err != nil {
		return err
	}
	respond(w, 200, users)
	return nil
}
func (srv *server) createTrainee(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	var in struct {
		Login    string `json:"login"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if !mentor.ValidLogin(in.Login) || in.Name == "" || !mentor.ValidText(in.Name, 100) || len(in.Password) < 12 || len(in.Password) > 72 || strings.TrimSpace(in.Password) == "" {
		return mentor.Invalid("укажите логин из 3–40 латинских символов, имя до 100 символов и пароль 12–72 байта")
	}
	trainee := mentor.User{Login: in.Login, Name: in.Name, Role: mentor.Trainee}
	if err := srv.Store.CreateTrainee(r.Context(), u.Login, trainee, in.Password); err != nil {
		return err
	}
	respond(w, 201, trainee)
	return nil
}

func (srv *server) templates(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	list, err := srv.Store.Templates(r.Context(), u.Login)
	if err != nil {
		return err
	}
	respond(w, 200, list)
	return nil
}

func (srv *server) createTemplate(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	var tpl mentor.Template
	if err := decode(r, &tpl); err != nil {
		return err
	}
	if err := tpl.Validate(); err != nil {
		return err
	}
	tpl.ID = mentor.ID()
	if err := srv.Store.CreateTemplate(r.Context(), u.Login, tpl); err != nil {
		return err
	}
	respond(w, 201, tpl)
	return nil
}

func number(r *http.Request, key string, fallback, maxValue int64) (int64, error) {
	value := r.URL.Query().Get(key)
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 1 || n > maxValue {
		return 0, mentor.Invalid("проверьте параметр " + key)
	}
	return n, nil
}

func now() time.Time { return time.Now().UTC() }
