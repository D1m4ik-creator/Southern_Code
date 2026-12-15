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

func (s *Store) ReadNotification(ctx context.Context, login string, id int64) error {
	res, err := s.db.Exec(ctx, "UPDATE task_notifications SET read_at=COALESCE(read_at,now()) WHERE recipient=$1 AND id=$2", login, id)
	if err == nil && res.RowsAffected() == 0 {
		return mentor.ErrNotFound
	}
	return err
}
