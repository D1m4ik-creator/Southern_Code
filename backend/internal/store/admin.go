package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func validPassword(s string) bool { return len(s) >= 12 && len(s) <= 72 && strings.TrimSpace(s) != "" }

func validName(s string) bool { return s != "" && mentor.ValidText(s, 100) }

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
	if err := setTaskAudit(ctx, tx); err != nil {
		return empty, err
	}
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
	// Preserve the assignment which authorized historical decisions before changing
	// the current mentor. Legacy records can be stamped only while their author
	// still matches the authorized assignment, never from arbitrary author text.
	rows, err := tx.Query(ctx, "SELECT body FROM tasks WHERE trainee=$1 ORDER BY id FOR UPDATE", login)
	if err != nil {
		return empty, err
	}
	tasks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mentor.Task, error) {
		var raw []byte
		var task mentor.Task
		if err := row.Scan(&raw); err != nil {
			return task, err
		}
		err := json.Unmarshal(raw, &task)
		return task, err
	})
	if err != nil {
		return empty, err
	}
	for _, task := range tasks {
		for i := range task.Stages {
			for j := range task.Stages[i].Submissions {
				r := task.Stages[i].Submissions[j].Review
				if r != nil && r.AssignedMentor == "" && r.Author == task.Mentor.Login {
					r.AssignedMentor = task.Mentor.Login
				}
			}
		}
		task.Mentor = m.User
		task.Version++
		raw, err := json.Marshal(task)
		if err != nil {
			return empty, err
		}
		if _, err = tx.Exec(ctx, "UPDATE tasks SET mentor=$2,version=$3,body=$4 WHERE id=$1", task.ID, target, task.Version, raw); err != nil {
			return empty, err
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE learning_plans SET mentor=$2,version=version+1 WHERE trainee=$1", login, target); err != nil {
		return empty, err
	}
	a.Supervisor = target
	return a, tx.Commit(ctx)
}
