package api

import (
	"context"
	"slices"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type learningInput struct {
	Trainee string `json:"trainee" jsonschema:"Логин стажёра своей группы"`
}

type compareVersionsInput struct {
	TaskID  string `json:"task_id"`
	StageID string `json:"stage_id"`
	From    *int   `json:"from,omitempty" jsonschema:"Номер исходной сдачи начиная с 1; по умолчанию предпоследняя"`
	To      *int   `json:"to,omitempty" jsonschema:"Номер итоговой сдачи начиная с 1; по умолчанию последняя"`
}

func (srv *server) registerLearningTools(server *mcp.Server) {
	profile := func(ctx context.Context, in learningInput) (learningProfile, error) {
		actor := connectorActor(ctx)
		login := strings.TrimSpace(in.Trainee)
		if login == "" || !mentor.ValidText(login, 140) {
			return learningProfile{}, mentor.Invalid("укажите логин стажёра")
		}
		return srv.learningProfile(ctx, actor, login)
	}
	addTool(server, "get_learning_path", "Индивидуальный план и порядок заданий стажёра своей группы.", true,
		func(ctx context.Context, in learningInput) (any, error) {
			p, err := profile(ctx, in)
			if err != nil {
				return nil, err
			}
			return map[string]any{"trainee": p.Trainee, "path": p.Path}, nil
		})
	addTool(server, "get_competencies", "Подтверждённые учебные результаты стажёра с основаниями расчёта; это не аттестация квалификации.", true,
		func(ctx context.Context, in learningInput) (any, error) {
			p, err := profile(ctx, in)
			if err != nil {
				return nil, err
			}
			return map[string]any{"trainee": p.Trainee, "competencies": p.Competencies, "calculation": p.Calculation}, nil
		})
	addTool(server, "get_recurring_errors", "Только повторные ошибки стажёра, подтверждённые решениями наставника.", true,
		func(ctx context.Context, in learningInput) (any, error) {
			p, err := profile(ctx, in)
			if err != nil {
				return nil, err
			}
			recurring := []mentor.LearningError{}
			for _, item := range p.Errors {
				if item.Recurring {
					recurring = append(recurring, item)
				}
			}
			return map[string]any{"trainee": p.Trainee, "errors": recurring, "calculation": p.Calculation}, nil
		})
	addTool(server, "get_recommendations", "Рекомендации по обучению на основе проверенных работ стажёра своей группы.", true,
		func(ctx context.Context, in learningInput) (any, error) {
			p, err := profile(ctx, in)
			if err != nil {
				return nil, err
			}
			return map[string]any{"trainee": p.Trainee, "recommendations": p.Recommendations, "calculation": p.Calculation}, nil
		})
	addTool(server, "get_mentor_workload", "Очередь проверок, время и нагрузка наставника своей группы.", true,
		func(ctx context.Context, _ struct{}) (any, error) {
			return srv.mentorWorkload(ctx, connectorActor(ctx))
		})
	addTool(server, "search_knowledge", "Поиск по базе знаний своей группы; до 10 статей с источниками.", true,
		func(ctx context.Context, in searchInput) (any, error) {
			actor := connectorActor(ctx)
			query := strings.TrimSpace(in.Query)
			if query == "" || !mentor.ValidText(query, 300) {
				return nil, mentor.Invalid("укажите поисковый запрос до 300 символов")
			}
			items, err := srv.Store.Knowledge(ctx, actor.Login, query)
			if err != nil {
				return nil, err
			}
			truncated := len(items) > 10
			if truncated {
				items = items[:10]
			}
			if items == nil {
				items = []mentor.KnowledgeArticle{}
			}
			return map[string]any{"items": items, "truncated": truncated}, nil
		})
	addTool(server, "compare_versions", "Сравнить две отправленные версии этапа по полям и вложениям с решениями наставника. Черновики не включаются.", true,
		func(ctx context.Context, in compareVersionsInput) (any, error) {
			actor := connectorActor(ctx)
			task, err := srv.Store.Task(ctx, actor.Login, in.TaskID)
			if err != nil {
				return nil, err
			}
			stage, err := task.Stage(in.StageID)
			if err != nil {
				return nil, err
			}
			return compareSubmittedVersions(task.ID, stage, in.From, in.To)
		})
}

type submissionVersion struct {
	Number     int               `json:"number"`
	Submission mentor.Submission `json:"submission"`
}

type fieldChange struct {
	Field  string  `json:"field"`
	Before *string `json:"before"`
	After  *string `json:"after"`
}

type versionComparison struct {
	TaskID       string            `json:"task_id"`
	StageID      string            `json:"stage_id"`
	From         submissionVersion `json:"from"`
	To           submissionVersion `json:"to"`
	FieldChanges []fieldChange     `json:"field_changes"`
	Added        []string          `json:"added_attachments"`
	Removed      []string          `json:"removed_attachments"`
}

func compareSubmittedVersions(taskID string, stage *mentor.Stage, from, to *int) (versionComparison, error) {
	count := len(stage.Submissions)
	last := count
	if to != nil {
		last = *to
	}
	first := last - 1
	if from != nil {
		first = *from
	}
	if first < 1 || last < 1 || first >= last || first > count || last > count {
		return versionComparison{}, mentor.Invalid("укажите номера сдач: 1 <= from < to <= число отправленных версий")
	}
	before, after := stage.Submissions[first-1], stage.Submissions[last-1]
	out := versionComparison{TaskID: taskID, StageID: stage.ID,
		From: submissionVersion{Number: first, Submission: before}, To: submissionVersion{Number: last, Submission: after},
		FieldChanges: []fieldChange{}, Added: []string{}, Removed: []string{}}
	keys := make([]string, 0, len(before.Work.Fields)+len(after.Work.Fields))
	for key := range before.Work.Fields {
		keys = append(keys, key)
	}
	for key := range after.Work.Fields {
		if _, ok := before.Work.Fields[key]; !ok {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		oldValue, oldPresent := before.Work.Fields[key]
		newValue, newPresent := after.Work.Fields[key]
		if oldPresent == newPresent && oldValue == newValue {
			continue
		}
		change := fieldChange{Field: key}
		if oldPresent {
			change.Before = &oldValue
		}
		if newPresent {
			change.After = &newValue
		}
		out.FieldChanges = append(out.FieldChanges, change)
	}
	for _, id := range after.Work.Attachments {
		if !slices.Contains(before.Work.Attachments, id) {
			out.Added = append(out.Added, id)
		}
	}
	for _, id := range before.Work.Attachments {
		if !slices.Contains(after.Work.Attachments, id) {
			out.Removed = append(out.Removed, id)
		}
	}
	return out, nil
}
