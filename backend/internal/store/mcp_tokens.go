package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
	"github.com/jackc/pgx/v5"
)

const mcpTokenPrefix = "sc_mcp_"

// RotateMCPToken atomically replaces the mentor's previous MCP credential.
// Locking the user also serializes password changes and explicit revocation.
func (s *Store) RotateMCPToken(ctx context.Context, login string, expires time.Time) (string, error) {
	if !expires.After(time.Now()) {
		return "", mentor.Invalid("срок действия MCP-токена должен быть в будущем")
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	token := mcpTokenPrefix + hex.EncodeToString(random[:])
	sum := sha256.Sum256([]byte(token))
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var role string
	if err := tx.QueryRow(ctx, "SELECT role FROM users WHERE login=$1 FOR UPDATE", login).Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", mentor.ErrForbidden
		}
		return "", err
	}
	if role != mentor.Mentor {
		return "", mentor.ErrForbidden
	}
	_, err = tx.Exec(ctx, `INSERT INTO mcp_tokens(login,token_hash,expires_at) VALUES($1,$2,$3)
        ON CONFLICT(login) DO UPDATE SET token_hash=EXCLUDED.token_hash,expires_at=EXCLUDED.expires_at`, login, sum[:], expires.UTC())
	if err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return token, nil
}

// RevokeMCPToken is idempotent and only permits an existing mentor account.
func (s *Store) RevokeMCPToken(ctx context.Context, login string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var role string
	if err := tx.QueryRow(ctx, "SELECT role FROM users WHERE login=$1 FOR UPDATE", login).Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return mentor.ErrForbidden
		}
		return err
	}
	if role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	if _, err := tx.Exec(ctx, "DELETE FROM mcp_tokens WHERE login=$1", login); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) MCPUser(ctx context.Context, token string) (mentor.User, error) {
	var u mentor.User
	if !strings.HasPrefix(token, mcpTokenPrefix) || len(token) != len(mcpTokenPrefix)+64 {
		return u, workflow.ErrLogin
	}
	if _, err := hex.DecodeString(token[len(mcpTokenPrefix):]); err != nil {
		return u, workflow.ErrLogin
	}
	sum := sha256.Sum256([]byte(token))
	err := s.db.QueryRow(ctx, `SELECT u.login,u.display_name,u.role
        FROM mcp_tokens t JOIN users u ON u.login=t.login
        WHERE t.token_hash=$1 AND t.expires_at>now() AND u.role='mentor'`, sum[:]).Scan(&u.Login, &u.Name, &u.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return mentor.User{}, workflow.ErrLogin
	}
	return u, err
}
