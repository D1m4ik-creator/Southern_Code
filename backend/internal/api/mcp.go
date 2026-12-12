package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The connector has its own credential, scoped to the seeded mentor's group.
// It can propose comments. Only a separate, authenticated HTTP review publishes them.
const connectorLogin = "mentor"

type taskInput struct {
	TaskID string `json:"task_id" jsonschema:"Идентификатор задания из get_progress"`
}
type stepInput struct {
	TaskID  string `json:"task_id"`
	StageID string `json:"stage_id"`
}
type feedbackInput struct {
	TaskID       string `json:"task_id"`
	StageID      string `json:"stage_id"`
	Version      int64  `json:"version" jsonschema:"Текущая версия карточки"`
	SubmissionID string `json:"submission_id" jsonschema:"ID последней отправки стажёра"`
	Text         string `json:"text" jsonschema:"Замечания и рекомендации наставнику на русском языке"`
}
type searchInput struct {
	Query string `json:"query" jsonschema:"Модель, обозначение или ключевые слова"`
}

func (srv *server) connector() http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "southern-code", Version: "1.0.0"}, nil)
	addTool(server, "get_progress", "Прогресс стажёров, очередь на проверку и запросы помощи.", true,
		func(ctx context.Context, _ struct{}) (any, error) {
			return srv.progress(ctx, mentor.User{Login: connectorLogin, Role: mentor.Mentor})
		})
	addTool(server, "get_task", "Задание, инструкции, исходные требования, журнал обсуждения и версии работ.", true,
		func(ctx context.Context, in taskInput) (any, error) {
			return srv.Store.Task(ctx, connectorLogin, in.TaskID)
		})
	addTool(server, "get_submission", "Присланные версии этапа с проверками и решениями наставника.", true,
		func(ctx context.Context, in stepInput) (any, error) {
			task, err := srv.Store.Task(ctx, connectorLogin, in.TaskID)
			if err != nil {
				return nil, err
			}
			stage, err := task.Stage(in.StageID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"version": task.Version, "status": stage.Status, "submissions": stage.Submissions}, nil
		})
	for name, kind := range map[string]string{"get_equipment": "equipment", "search_tools": "tools", "search_handbook": "handbook", "search_capabilities": "capabilities"} {
		descriptions := map[string]string{
			"equipment":    "Найти оборудование и ограничения с номером страницы.",
			"tools":        "Найти позиции склада, остатки и ячейки. Совместимость проверяет специалист.",
			"handbook":     "Найти фрагменты учебного пособия и номера страниц.",
			"capabilities": "Найти строки из описания возможностей предприятия.",
		}
		addTool(server, name, descriptions[kind], true, func(ctx context.Context, in searchInput) (any, error) {
			query := strings.TrimSpace(in.Query)
			if query == "" || !mentor.ValidText(query, 140) {
				return nil, mentor.Invalid("проверьте поисковый запрос")
			}
			return map[string]any{"items": srv.Assistant.Catalog.Search(kind, query, 6)}, nil
		})
	}
	mcp.AddTool(server, tool("get_drawing", "Карточка источников задания и доступное изображение технических требований.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in taskInput) (*mcp.CallToolResult, any, error) {
			task, err := srv.Store.Task(ctx, connectorLogin, in.TaskID)
			if err != nil {
				return nil, nil, publicError(err)
			}
			content, _ := json.Marshal(task.Part)
			result := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(content)}}}
			seen := map[string]bool{}
			for _, src := range task.Part.Sources {
				if seen[src.File] || !strings.HasSuffix(src.File, ".png") || !srv.available(src.File) {
					continue
				}
				seen[src.File] = true
				data, err := os.ReadFile(filepath.Join(srv.DataDir, src.File))
				if err != nil {
					return nil, nil, mentor.ErrNotFound
				}
				result.Content = append(result.Content, &mcp.ImageContent{Data: data, MIMEType: "image/png"})
			}
			return result, nil, nil
		})
	mcp.AddTool(server, tool("get_submission_image", "Открыть изображение или документ из отправленной на проверку работы.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
			TaskID string `json:"task_id"`
			FileID string `json:"file_id"`
		}) (*mcp.CallToolResult, any, error) {
			task, err := srv.Store.Task(ctx, connectorLogin, in.TaskID)
			if err != nil {
				return nil, nil, publicError(err)
			}
			for _, stage := range task.Stages {
				for _, sub := range stage.Submissions {
					if !slices.Contains(sub.Work.Attachments, in.FileID) {
						continue
					}
					data, err := srv.Store.Content(ctx, task.ID, in.FileID)
					if err != nil {
						return nil, nil, publicError(err)
					}
					mime := http.DetectContentType(data)
					var content mcp.Content
					switch mime {
					case "image/png", "image/jpeg":
						content = &mcp.ImageContent{Data: data, MIMEType: mime}
					case "application/pdf":
						content = &mcp.EmbeddedResource{Resource: &mcp.ResourceContents{
							URI: "southern://tasks/" + task.ID + "/files/" + in.FileID, Blob: data, MIMEType: mime,
						}}
					default:
						content = &mcp.TextContent{Text: string(data)}
					}
					return &mcp.CallToolResult{Content: []mcp.Content{content}}, nil, nil
				}
			}
			return nil, nil, mentor.ErrNotFound
		})
	addTool(server, "save_feedback", "Сохранить закрытый черновик замечаний по последней версии. Публикацию и решение выполняет наставник в приложении.", false,
		func(ctx context.Context, in feedbackInput) (any, error) {
			flow := workflow.Service{Tasks: srv.Store}
			actor := mentor.User{Login: connectorLogin, Role: mentor.Mentor}
			task, err := flow.EditStage(ctx, actor, mentor.Mentor, in.TaskID, in.StageID, in.Version,
				func(_ *mentor.Task, stage *mentor.Stage) error { return stage.Suggest(in.SubmissionID, in.Text) })
			if err != nil {
				return nil, err
			}
			return map[string]any{"status": "draft", "version": task.Version}, nil
		})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 256 << 10, PropagateRequestCancellation: true})
	protected := http.NewCrossOriginProtection().Handler(handler)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(bearer(r)), []byte(srv.MCPToken)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			fail(w, 401, "unauthorized", "нужен токен коннектора")
			return
		}
		protected.ServeHTTP(w, r)
	})
}

func tool(name, description string, readOnly bool) *mcp.Tool {
	openWorld := false
	return &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly, OpenWorldHint: &openWorld}}
}

func addTool[In any](server *mcp.Server, name, description string, readOnly bool, handler func(context.Context, In) (any, error)) {
	mcp.AddTool(server, tool(name, description, readOnly), func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		value, err := handler(ctx, in)
		return nil, value, publicError(err)
	})
}

func publicError(err error) error {
	if err == nil || errors.Is(err, mentor.ErrInvalid) || errors.Is(err, mentor.ErrState) || errors.Is(err, mentor.ErrConflict) || errors.Is(err, mentor.ErrNotFound) {
		return err
	}
	return errors.New("не удалось выполнить операцию")
}
