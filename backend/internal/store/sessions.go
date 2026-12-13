package store

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateSession(ctx context.Context, session workflow.Session, refreshToken string) error {
	if session.ID == "" || session.Login == "" || refreshToken == "" || session.CreatedAt.IsZero() ||
		!session.ExpiresAt.After(session.CreatedAt) || !session.ExpiresAt.After(time.Now()) {
		return workflow.ErrSession
	}
	sum := sha256.Sum256([]byte(refreshToken))
	_, err := s.db.Exec(ctx, `WITH expired AS (DELETE FROM web_sessions WHERE expires_at<=clock_timestamp())
        INSERT INTO web_sessions(id,login,refresh_hash,user_agent,created_at,expires_at)
        VALUES($1,$2,$3,$4,$5,$6)`, session.ID, session.Login, sum[:], session.UserAgent, session.CreatedAt, session.ExpiresAt)
	return err
}

// SessionUser is called only after verifying the JWT signature and claims.
func (s *Store) SessionUser(ctx context.Context, login, id string) (mentor.User, error) {
	var u mentor.User
	err := s.db.QueryRow(ctx, `SELECT u.login,u.display_name,u.role FROM web_sessions s JOIN users u ON u.login=s.login
        WHERE s.login=$1 AND s.id=$2 AND s.expires_at>clock_timestamp()`, login, id).Scan(&u.Login, &u.Name, &u.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		err = workflow.ErrSession
	}
	return u, err
}

// RotateSession accepts only a verified refresh JWT. A stale token for this
// session revokes the whole session, including previously issued access JWTs.
func (s *Store) RotateSession(ctx context.Context, login, id, oldRefresh, newRefresh string) (mentor.User, error) {
	if newRefresh == "" {
		return mentor.User{}, workflow.ErrSession
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return mentor.User{}, err
	}
	defer tx.Rollback(ctx)
	var currentHash []byte
	err = tx.QueryRow(ctx, `SELECT refresh_hash FROM web_sessions WHERE login=$1 AND id=$2 FOR UPDATE`, login, id).Scan(&currentHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return mentor.User{}, workflow.ErrSession
	}
	if err != nil {
		return mentor.User{}, err
	}
	// Check the absolute deadline after obtaining the lock; a waiting rotation
	// must not revive a session that expired while another request held it.
	var live bool
	if err = tx.QueryRow(ctx, `SELECT expires_at>clock_timestamp() FROM web_sessions WHERE login=$1 AND id=$2`, login, id).Scan(&live); err != nil {
		return mentor.User{}, err
	}
	oldHash := sha256.Sum256([]byte(oldRefresh))
	if !live || subtle.ConstantTimeCompare(currentHash, oldHash[:]) != 1 {
		if _, err = tx.Exec(ctx, `DELETE FROM web_sessions WHERE login=$1 AND id=$2`, login, id); err != nil {
			return mentor.User{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return mentor.User{}, err
		}
		return mentor.User{}, workflow.ErrSession
	}
	newHash := sha256.Sum256([]byte(newRefresh))
	if _, err = tx.Exec(ctx, `UPDATE web_sessions SET refresh_hash=$3 WHERE login=$1 AND id=$2`, login, id, newHash[:]); err != nil {
		return mentor.User{}, err
	}
	var u mentor.User
	if err = tx.QueryRow(ctx, `SELECT login,display_name,role FROM users WHERE login=$1`, login).Scan(&u.Login, &u.Name, &u.Role); err != nil {
		return mentor.User{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return mentor.User{}, err
	}
	return u, nil
}

func (s *Store) Sessions(ctx context.Context, login string) ([]workflow.Session, error) {
	rows, err := s.db.Query(ctx, `SELECT id,login,user_agent,created_at,expires_at FROM web_sessions
        WHERE login=$1 AND expires_at>clock_timestamp() ORDER BY created_at DESC,id`, login)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (workflow.Session, error) {
		var session workflow.Session
		err := row.Scan(&session.ID, &session.Login, &session.UserAgent, &session.CreatedAt, &session.ExpiresAt)
		return session, err
	})
}

func (s *Store) RevokeSession(ctx context.Context, login, id string) error {
	result, err := s.db.Exec(ctx, `DELETE FROM web_sessions WHERE login=$1 AND id=$2`, login, id)
	if err == nil && result.RowsAffected() == 0 {
		return mentor.ErrNotFound
	}
	return err
}

func (s *Store) RevokeAllSessions(ctx context.Context, login string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM web_sessions WHERE login=$1`, login)
	return err
}
