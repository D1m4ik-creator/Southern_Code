package store

import (
	"context"
	"errors"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
	"github.com/jackc/pgx/v5"
	"strconv"
	"strings"
	"time"
)

func setTaskAudit(ctx context.Context, tx pgx.Tx) error {
	audit := workflow.AuditFrom(ctx)
	_, err := tx.Exec(ctx, "SELECT set_config('southern.actor',$1,true),set_config('southern.reason',$2,true)", audit.Actor, audit.Reason)
	return err
}
func scanTaskVersion(row pgx.Row) (mentor.TaskVersion, error) {
	var v mentor.TaskVersion
	var task mentor.Task
	err := row.Scan(&v.Version, &v.RecordedAt, &v.Actor, &v.Reason, &v.RestoredFrom, &task)
	if errors.Is(err, pgx.ErrNoRows) {
		err = mentor.ErrNotFound
	}
	v.Total = len(task.Stages)
	v.Documents = len(task.Documents)
	for _, stage := range task.Stages {
		if stage.Status == mentor.Accepted {
			v.Accepted++
		}
	}
	v.Task = &task
	return v, err
}
func (s *Store) TaskVersions(ctx context.Context, login, id string, before int64, limit int) ([]mentor.TaskVersion, error) {
	rows, err := s.db.Query(ctx, `SELECT v.version,v.recorded_at,v.actor,v.reason,v.restored_from,v.body
 FROM task_versions v JOIN tasks t ON t.id=v.task_id
 WHERE v.task_id=$1 AND (t.mentor=$2 OR t.trainee=$2) AND ($3::bigint=0 OR v.version<$3)
 ORDER BY v.version DESC LIMIT $4`, id, login, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (mentor.TaskVersion, error) {
		v, err := scanTaskVersion(row)
		v.Task = nil
		return v, err
	})
}
func (s *Store) TaskVersion(ctx context.Context, login, id string, version int64) (mentor.TaskVersion, error) {
	return scanTaskVersion(s.db.QueryRow(ctx, `SELECT v.version,v.recorded_at,v.actor,v.reason,v.restored_from,v.body
 FROM task_versions v JOIN tasks t ON t.id=v.task_id WHERE v.task_id=$1 AND v.version=$3 AND (t.mentor=$2 OR t.trainee=$2)`, id, login, version))
}
func (s *Store) DocumentHistory(ctx context.Context, login, id string) ([]mentor.Document, error) {
	rows, err := s.db.Query(ctx, `SELECT h.document FROM task_document_history h JOIN tasks t ON t.id=h.task_id
 WHERE h.task_id=$1 AND (t.mentor=$2 OR t.trainee=$2) ORDER BY h.document->>'created_at',h.file_id`, id, login)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (mentor.Document, error) {
		var d mentor.Document
		err := row.Scan(&d)
		return d, err
	})
}
func (s *Store) RestoreTask(ctx context.Context, user mentor.User, id string, version, source int64, reason string) (*mentor.Task, error) {
	if user.Role != mentor.Mentor {
		return nil, mentor.ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || !mentor.ValidText(reason, 1000) {
		return nil, mentor.Invalid("укажите причину восстановления до 1000 символов")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var current mentor.Task
	err = tx.QueryRow(ctx, "SELECT body FROM tasks WHERE id=$1 AND mentor=$2 FOR UPDATE", id, user.Login).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, mentor.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err = workflow.CheckVersion(&current, version); err != nil {
		return nil, err
	}
	if source <= 0 || source >= version {
		return nil, mentor.Invalid("выберите предыдущую версию задания")
	}
	snapshot, err := scanTaskVersion(tx.QueryRow(ctx, "SELECT version,recorded_at,actor,reason,restored_from,body FROM task_versions WHERE task_id=$1 AND version=$2", id, source))
	if err != nil {
		return nil, err
	}
	restored := snapshot.Task
	for i := range restored.Stages {
		stage := &restored.Stages[i]
		if restored.Mentor.Login != current.Mentor.Login {
			stage.FeedbackDraft = ""
		}
		for j := range stage.Submissions {
			review := stage.Submissions[j].Review
			if review != nil && review.AssignedMentor == "" && review.Author == restored.Mentor.Login {
				review.AssignedMentor = restored.Mentor.Login
			}
		}
	}
	// A restored running clock must not charge the time since the historical snapshot.
	for _, timer := range restored.ReviewTimers {
		if timer.Status == "running" {
			timer.Seconds = timer.Elapsed(snapshot.RecordedAt)
			timer.RunningSince = nil
			timer.Status = "paused"
		}
	}
	restored.ID = current.ID
	restored.Mentor = current.Mentor
	restored.Trainee = current.Trainee
	restored.CreatedAt = current.CreatedAt
	restored.Version = current.Version + 1
	restored.UpdatedAt = time.Now().UTC()
	restoredAt := restored.UpdatedAt
	restored.RestoredAt = &restoredAt
	restored.RestoredFrom = source
	ctx = workflow.WithAudit(ctx, user.Login, reason)
	if err = setTaskAudit(ctx, tx); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('southern.restore_from',$1,true)", strconv.FormatInt(source, 10)); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "UPDATE tasks SET version=$2,updated_at=$3,body=$4 WHERE id=$1", id, restored.Version, restored.UpdatedAt, restored); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return restored, nil
}
