package store

import (
	"context"
	"errors"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateTemplate(ctx context.Context, login string, tpl mentor.Template) error {
	_, err := s.db.Exec(ctx, "INSERT INTO templates(id,mentor,body) VALUES($1,$2,$3)", tpl.ID, login, tpl)
	return err
}

func (s *Store) Templates(ctx context.Context, login string) ([]mentor.Template, error) {
	rows, err := s.db.Query(ctx, "SELECT body FROM templates WHERE mentor=$1 ORDER BY created_at DESC,id", login)
	if err != nil {
		return nil, err
	}
	custom, err := pgx.CollectRows(rows, pgx.RowTo[mentor.Template])
	if err != nil {
		return nil, err
	}
	return append(mentor.Builtins(), custom...), nil
}

func (s *Store) Template(ctx context.Context, login, id string) (mentor.Template, error) {
	for _, tpl := range mentor.Builtins() {
		if tpl.ID == id {
			return tpl, nil
		}
	}
	var tpl mentor.Template
	err := s.db.QueryRow(ctx, "SELECT body FROM templates WHERE mentor=$1 AND id=$2", login, id).Scan(&tpl)
	if errors.Is(err, pgx.ErrNoRows) {
		err = mentor.ErrNotFound
	}
	return tpl, err
}
