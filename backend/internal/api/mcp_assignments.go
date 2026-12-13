package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type assignToolInput struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Trainee     string `json:"trainee" jsonschema:"Логин из get_progress"`
	Template    string `json:"template_id" jsonschema:"ID из list_templates"`
	RequestID   string `json:"request_id" jsonschema:"Уникальный ключ назначения длиной 8–100 символов. При повторе запроса оставь тот же ключ."`
}

type planToolInput struct {
	Trainee string   `json:"trainee" jsonschema:"Логин из get_progress"`
	Version int64    `json:"version" jsonschema:"Текущая версия плана из get_learning_path. Для первого сохранения 0."`
	Goal    string   `json:"goal"`
	TaskIDs []string `json:"task_ids" jsonschema:"Приоритетные задания по порядку. Пустой массив снимает приоритеты."`
}

func (srv *server) registerAssignmentTools(server *mcp.Server) {
	addTool(server, "list_templates", "Доступные наставнику шаблоны для назначения заданий через create_task.", true,
		func(ctx context.Context, _ struct{}) (any, error) {
			templates, err := srv.Store.Templates(ctx, connectorActor(ctx).Login)
			if err != nil {
				return nil, err
			}
			return map[string]any{"templates": templates}, nil
		})
	addTool(server, "create_task", "Назначить задание своему стажёру только по явной команде наставника. Перед назначением сверь логин и шаблон. Сохраняй request_id при повторе.", false, srv.assignFromConnector)
	addTool(server, "update_learning_plan", "Изменить цель и порядок заданий по явной команде наставника. Сначала получи текущую версию плана. При конфликте покажи изменения наставнику.", false,
		func(ctx context.Context, in planToolInput) (any, error) {
			return srv.savePlan(ctx, connectorActor(ctx), in.Trainee, planInput{Version: &in.Version, Goal: in.Goal, TaskIDs: in.TaskIDs})
		})
}

func (srv *server) assignFromConnector(ctx context.Context, in assignToolInput) (any, error) {
	actor := connectorActor(ctx)
	key := strings.TrimSpace(in.RequestID)
	if len([]rune(key)) < 8 || !mentor.ValidText(key, 100) {
		return nil, mentor.Invalid("укажите уникальный request_id длиной 8–100 символов")
	}
	task, err := srv.buildTask(ctx, actor, assignmentInput{Title: in.Title, Description: in.Description, Trainee: in.Trainee, Template: in.Template})
	if err != nil {
		return nil, err
	}
	// A transport retry must not assign the same task twice, even across replicas.
	sum := sha256.Sum256([]byte("mcp:assign\x00" + actor.Login + "\x00" + key))
	task.ID = hex.EncodeToString(sum[:16])
	if err := srv.Store.Create(ctx, task); err != nil {
		if !errors.Is(err, mentor.ErrConflict) {
			return nil, err
		}
		previous, err := srv.Store.Task(ctx, actor.Login, task.ID)
		if err != nil {
			return nil, err
		}
		if previous.Mentor.Login != actor.Login || previous.Title != task.Title || previous.Description != task.Description || previous.Trainee.Login != task.Trainee.Login || previous.Part.ID != task.Part.ID {
			return nil, mentor.Invalid("request_id уже использован для другого назначения")
		}
		return previous.Progress(), nil
	}
	return task.Progress(), nil
}
