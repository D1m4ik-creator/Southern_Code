package store

import (
	"context"
	"errors"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func validPassword(s string) bool { return len(s) >= 12 && len(s) <= 72 && strings.TrimSpace(s) != "" }

func validName(s string) bool     { return s != "" && mentor.ValidText(s, 100) }

const accountFields = "login,display_name,role,coalesce(supervisor,'')"

func readAccount(row pgx.Row) (mentor.Account, error) {
	var a mentor.Account
	err := row.Scan(&a.Login, &a.Name, &a.Role, &a.Supervisor)
	if errors.Is(err, pgx.ErrNoRows) {
		err = mentor.ErrNotFound
	}
	return a, err
}

func (s *Store) Accounts(ctx context.Context) ([]mentor.Account, error) {
	rows, err := s.db.Query(ctx, "SELECT "+accountFields+" FROM users ORDER BY login")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (mentor.Account, error) { return readAccount(row) })
}

func (s *Store) AddAccount(ctx context.Context, a mentor.Account, password string) error {
	if a.Role == mentor.Mentor && a.Supervisor == "" {
		return s.CreateMentor(ctx, a.Login, a.Name, password)
	}
	if a.Role != mentor.Trainee || !mentor.ValidLogin(a.Supervisor) || !mentor.ValidLogin(a.Login) || !validName(a.Name) || !validPassword(password) {
		return mentor.Invalid("проверьте роль, наставника, логин, имя и пароль")
	}
	var found bool
	if err := s.db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE login=$1 AND role='mentor')", a.Supervisor).Scan(&found); err != nil {
		return err
	}
	if !found {
		return mentor.ErrNotFound
	}
	return s.CreateTrainee(ctx, a.Supervisor, a.User, password)
}

func (s *Store) EditAccount(ctx context.Context, login string, name, password *string) (mentor.Account, error) {
	var empty mentor.Account
	if name == nil && password == nil {
		return empty, mentor.Invalid("укажите имя или пароль")
	}
	if name != nil {
		*name = strings.TrimSpace(*name)
		if !validName(*name) {
			return empty, mentor.Invalid("нужно имя до 100 символов")
		}
	}
	var hash []byte
	if password != nil {
		if login == "mentor" || login == "trainee" {
			return empty, mentor.Invalid("пароль встроенного пользователя меняется через .env")
		}
		if !validPassword(*password) {
			return empty, mentor.Invalid("нужен пароль 12–72 байта")
		}
		var err error
		hash, err = bcrypt.GenerateFromPassword([]byte(*password), bcrypt.DefaultCost)
		if err != nil {
			return empty, err
		}
	}
	a, err := readAccount(s.db.QueryRow(ctx, `UPDATE users SET display_name=coalesce($2,display_name),
 password_hash=coalesce($3,password_hash) WHERE login=$1 AND role<>'admin' RETURNING `+accountFields, login, name, hash))
	return a, err
}

func (s *Store) AssignMentor(ctx context.Context, login, target string) (mentor.Account, error) {
	var empty mentor.Account
	if !mentor.ValidLogin(login) || !mentor.ValidLogin(target) || login == target {
		return empty, mentor.Invalid("проверьте логины")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(ctx)
	a, err := readAccount(tx.QueryRow(ctx, "SELECT "+accountFields+" FROM users WHERE login=$1 AND role='trainee' FOR UPDATE", login))
	if err != nil || a.Supervisor == target {
		return a, err
	}
	m, err := readAccount(tx.QueryRow(ctx, "SELECT "+accountFields+" FROM users WHERE login=$1 AND role='mentor' FOR SHARE", target))
	if err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, "UPDATE users SET supervisor=$2 WHERE login=$1", login, target); err != nil {
		return empty, err
	}
	// Bump both revisions to reject writes from the previous mentor's open tabs.
	if _, err = tx.Exec(ctx, `UPDATE tasks SET mentor=$2,version=version+1,
 body=body || jsonb_build_object('mentor',$3::jsonb,'version',version+1)
 WHERE trainee=$1`, login, target, m.User); err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, "UPDATE learning_plans SET mentor=$2,version=version+1 WHERE trainee=$1", login, target); err != nil {
		return empty, err
	}
	a.Supervisor = target
	return a, tx.Commit(ctx)
}
