package store

import (
	"context"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/jackc/pgx/v5"
)

func (s *Store) Notifications(ctx context.Context, login string, before, limit int64) ([]mentor.Notification, error) {
	rows, err := s.db.Query(ctx, `SELECT n.id,n.kind,n.task_id,t.body->>'title',n.stage_id,n.created_at,n.read_at
 FROM task_notifications n JOIN tasks t ON t.id=n.task_id
 WHERE n.recipient=$1 AND ($2::bigint=0 OR n.id<$2)
 ORDER BY n.id DESC LIMIT $3`, login, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[mentor.Notification])
}

// NotificationSummary is scoped to the recipient, independently of pagination.
func (s *Store) NotificationSummary(ctx context.Context, login string) (int64, int64, error) {
	var unread, last int64
	err := s.db.QueryRow(ctx, "SELECT count(*) FILTER (WHERE read_at IS NULL),coalesce(max(id),0) FROM task_notifications WHERE recipient=$1", login).Scan(&unread, &last)
	return unread, last, err
}

func (s *Store) ReadNotification(ctx context.Context, login string, id int64) error {
	res, err := s.db.Exec(ctx, "UPDATE task_notifications SET read_at=COALESCE(read_at,now()) WHERE recipient=$1 AND id=$2", login, id)
	if err == nil && res.RowsAffected() == 0 {
		return mentor.ErrNotFound
	}
	return err
}

func (s *Store) NotificationsAfter(ctx context.Context, login string, after, limit int64) ([]mentor.Notification, error) {
	rows, err := s.db.Query(ctx, `SELECT n.id,n.kind,n.task_id,t.body->>'title',n.stage_id,n.created_at,n.read_at
 FROM task_notifications n JOIN tasks t ON t.id=n.task_id
 WHERE n.recipient=$1 AND n.id>$2 ORDER BY n.id LIMIT $3`, login, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[mentor.Notification])
}

// GenerateOverdue runs concurrently on multiple API instances safely.
func (s *Store) GenerateOverdue(ctx context.Context) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(509843275)"); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO task_notifications(recipient,task_id,stage_id,kind,deadline_key)
 SELECT recipients.login,t.id,current_stage.value->>'id','overdue',t.body->>'due_at'
 FROM tasks t
 CROSS JOIN LATERAL (SELECT value FROM jsonb_array_elements(t.body->'stages') WHERE value->>'status'<>'accepted' LIMIT 1) current_stage
 CROSS JOIN LATERAL (VALUES(t.mentor),(t.trainee)) recipients(login)
 WHERE t.body->>'due_at' IS NOT NULL AND (t.body->>'due_at')::timestamptz < now()
 ON CONFLICT(recipient,task_id,deadline_key) WHERE deadline_key IS NOT NULL DO NOTHING`)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
