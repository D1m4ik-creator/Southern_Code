package store

import (
	"context"
	"fmt"
	"slices"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/jackc/pgx/v5"
)

// ChatMemory returns at most four turns for the same task and login.
// Up to two slots are reserved for earlier stages; GET history stays stage-local.
// Stage labels only decorate model input, never persisted conversation records.
func (s *Store) ChatMemory(ctx context.Context, task *mentor.Task, stageID, login string) ([]mentor.Turn, error) {
	previous := []string{}
	numbers := map[string]int{}
	found := false
	for i, stage := range task.Stages {
		numbers[stage.ID] = i + 1
		if stage.ID == stageID {
			found = true
			break
		}
		previous = append(previous, stage.ID)
	}
	if !found {
		return nil, mentor.ErrNotFound
	}
	current, err := s.History(ctx, task.ID, stageID, login, 0, 4)
	if err != nil {
		return nil, err
	}
	for i := range current {
		current[i].Question = fmt.Sprintf("[Этап %d (ID: %s)]\n%s", numbers[stageID], stageID, current[i].Question)
	}
	if len(previous) == 0 {
		return current, nil
	}
	rows, err := s.db.Query(ctx, `SELECT id,stage,turn FROM conversations
 WHERE task_id=$1 AND login=$2 AND stage=ANY($3::text[])
 ORDER BY id DESC LIMIT 2`, task.ID, login, previous)
	if err != nil {
		return nil, err
	}
	earlier, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (mentor.Turn, error) {
		var turn mentor.Turn
		var stage string
		var id int64
		err := r.Scan(&id, &stage, &turn)
		turn.ID = id
		turn.Question = fmt.Sprintf("[Этап %d (ID: %s)]\n%s", numbers[stage], stage, turn.Question)
		return turn, err
	})
	if err != nil {
		return nil, err
	}
	current = current[:min(len(current), 4-len(earlier))]
	result := append(current, earlier...)
	slices.SortFunc(result, func(a, b mentor.Turn) int {
		if a.ID > b.ID {
			return -1
		}
		if a.ID < b.ID {
			return 1
		}
		return 0
	})
	return result, nil
}
