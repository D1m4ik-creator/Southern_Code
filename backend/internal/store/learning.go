package store

import (
	"context"
	"errors"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/jackc/pgx/v5"
)

// Empty trainee selects the mentor's whole group for workload calculations.
func (s *Store) LearningTasks(ctx context.Context, login, trainee string) ([]mentor.Task, error) {
	rows, err := s.db.Query(ctx, `SELECT body FROM tasks
 WHERE (mentor=$1 OR trainee=$1) AND ($2='' OR trainee=$2)
 ORDER BY (body->>'created_at')::timestamptz, id`, login, trainee)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[mentor.Task])
}

func (s *Store) Plan(ctx context.Context, trainee string) (mentor.Plan, error) {
	var p mentor.Plan
	err := s.db.QueryRow(ctx, "SELECT version,goal,task_ids FROM learning_plans WHERE trainee=$1", trainee).Scan(&p.Version, &p.Goal, &p.TaskIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return mentor.Plan{TaskIDs: []string{}}, nil
	}
	return p, err
}

func (s *Store) SavePlan(ctx context.Context, supervisor, trainee string, p mentor.Plan) error {
	var query string
	if p.Version == 0 {
		query = `INSERT INTO learning_plans (mentor,trainee,goal,task_ids,version)
  SELECT $1,$2,$3,$4,$5::bigint+1 FROM users WHERE login=$2 AND supervisor=$1 FOR SHARE ON CONFLICT DO NOTHING`
	} else {
		query = `UPDATE learning_plans SET goal=$3,task_ids=$4,version=version+1
  WHERE mentor=$1 AND trainee=$2 AND version=$5`
	}
	result, err := s.db.Exec(ctx, query, supervisor, trainee, p.Goal, p.TaskIDs, p.Version)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return mentor.ErrConflict
	}
	return nil
}
