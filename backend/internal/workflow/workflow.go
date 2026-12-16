// Package workflow coordinates application use cases through persistence ports.
package workflow

import (
	"context"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

type Tasks interface {
	Task(context.Context, string, string) (*mentor.Task, error)
	Save(context.Context, *mentor.Task, []byte) error
}

type Service struct {
	Tasks Tasks
}

type Change func(*mentor.Task, *mentor.Stage) error

func CheckVersion(task *mentor.Task, version int64) error {
	if version <= 0 {
		return mentor.Invalid("укажите текущую version")
	}
	if version != task.Version {
		return mentor.ErrConflict
	}
	return nil
}

// EditStage checks the actor and version before invoking the use case. Save
// repeats the version check in the database even after a slow model call.
func (s Service) EditStage(ctx context.Context, actor mentor.User, requiredRole, taskID, stageID string, version int64, change Change) (*mentor.Task, error) {
	if requiredRole != "" && actor.Role != requiredRole {
		return nil, mentor.ErrForbidden
	}
	if AuditFrom(ctx).Actor == "" {
		ctx = WithAudit(ctx, actor.Login, "Изменено задание")
	}
	task, err := s.Tasks.Task(ctx, actor.Login, taskID)
	if err != nil {
		return nil, err
	}
	if err = CheckVersion(task, version); err != nil {
		return nil, err
	}
	stage, err := task.Stage(stageID)
	if err != nil {
		return nil, err
	}
	if err = change(task, stage); err != nil {
		return nil, err
	}
	if err = s.Tasks.Save(ctx, task, nil); err != nil {
		return nil, err
	}
	return task, nil
}
