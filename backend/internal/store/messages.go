package store

import (
	"context"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/jackc/pgx/v5"
)

type Message struct {
	ID        int64     `json:"id"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) Contacts(ctx context.Context, login string) ([]mentor.User, error) {
	rows, err := s.db.Query(ctx, `SELECT login,display_name,role FROM users
        WHERE supervisor=$1 OR login=(SELECT supervisor FROM users WHERE login=$1) ORDER BY display_name,login`, login)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[mentor.User])
}

func (s *Store) CheckContact(ctx context.Context, login, other string) error {
	var allowed bool
	err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users
        WHERE (login=$1 AND supervisor=$2) OR (login=$2 AND supervisor=$1))`, login, other).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return mentor.ErrNotFound
	}
	return nil
}

func (s *Store) Messages(ctx context.Context, login, other string, after int64, limit int) ([]Message, error) {
	if err := s.CheckContact(ctx, login, other); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT id,sender,recipient,body,created_at FROM direct_messages WHERE
        ((sender=$1 AND recipient=$2) OR (sender=$2 AND recipient=$1)) AND id>$3 ORDER BY id LIMIT $4`,
		login, other, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Message])
}

func (s *Store) Send(ctx context.Context, login, other, text string) (Message, error) {
	if err := s.CheckContact(ctx, login, other); err != nil {
		return Message{}, err
	}
	msg := Message{From: login, To: other, Text: text}
	err := s.db.QueryRow(ctx, `INSERT INTO direct_messages(sender,recipient,body) VALUES($1,$2,$3)
        RETURNING id,created_at`, login, other, text).Scan(&msg.ID, &msg.CreatedAt)
	return msg, err
}
