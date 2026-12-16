// Package store keeps users, hashed sessions and versioned assignments in PostgreSQL.
package store

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

//go:embed schema.sql
var schema string

//go:embed inbox.sql
var inboxSchema string

//go:embed task_history.sql
var taskHistorySchema string

type Store struct {
	db              *pgxpool.Pool
	missingUserHash []byte
}

func Open(ctx context.Context, url string) (*Store, error) {
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, errors.New("проверьте параметры PostgreSQL")
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, errors.New("не удалось подключиться к PostgreSQL")
	}
	missingUserHash, err := bcrypt.GenerateFromPassword([]byte(mentor.ID()), bcrypt.DefaultCost)
	if err != nil {
		db.Close()
		return nil, errors.New("не удалось инициализировать проверку паролей")
	}
	return &Store{db: db, missingUserHash: missingUserHash}, nil
}

func (s *Store) Close()                         { s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.Ping(ctx) }

func (s *Store) Init(ctx context.Context, mentorPassword, traineePassword string) error {
	return s.initUsers(ctx, "", "", mentorPassword, traineePassword)
}

func (s *Store) InitWithAdmin(ctx context.Context, login, password, mentorPassword, traineePassword string) error {
	if login == "" {
		login = "admin"
	}
	if !mentor.ValidLogin(login) || login == "mentor" || login == "trainee" || !validPassword(password) {
		return fmt.Errorf("проверьте ADMIN_LOGIN и ADMIN_PASSWORD (12–72 байта)")
	}
	return s.initUsers(ctx, login, password, mentorPassword, traineePassword)
}

func (s *Store) initUsers(ctx context.Context, login, password, mentorPassword, traineePassword string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(509843274)"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, schema+"\n"+inboxSchema+"\n"+taskHistorySchema); err != nil {
		return err
	}
	if login != "" {
		var conflict bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE (role='admin') <> (login=$1))", login).Scan(&conflict); err != nil {
			return err
		}
		if conflict {
			return fmt.Errorf("ADMIN_LOGIN занят или отличается от существующего администратора")
		}
	}
	for _, seed := range []struct {
		login, name, role, password string
		mentor                      any
	}{
		{"mentor", "Наставник", mentor.Mentor, mentorPassword, nil},
		{"trainee", "Начинающий технолог", mentor.Trainee, traineePassword, "mentor"},
		{login, "Администратор", mentor.Admin, password, nil},
	} {
		if seed.login == "" {
			continue
		}
		if len(seed.password) < 12 || len(seed.password) > 72 {
			return fmt.Errorf("для %s нужен пароль длиной 12–72 байта", seed.login)
		}
		var current []byte
		err := tx.QueryRow(ctx, "SELECT password_hash FROM users WHERE login=$1", seed.login).Scan(&current)
		if err == nil && bcrypt.CompareHashAndPassword(current, []byte(seed.password)) == nil {
			continue
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(seed.password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO users(login,display_name,role,supervisor,password_hash)
            VALUES($1,$2,$3,$4,$5) ON CONFLICT(login) DO UPDATE SET password_hash=EXCLUDED.password_hash WHERE users.role=EXCLUDED.role`,
			seed.login, seed.name, seed.role, seed.mentor, hash)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) Authenticate(ctx context.Context, login, password string) (mentor.User, error) {
	if len(password) > 72 {
		return mentor.User{}, workflow.ErrLogin
	}
	var u mentor.User
	var hash []byte
	err := s.db.QueryRow(ctx, "SELECT login, display_name, role, password_hash FROM users WHERE login=$1", login).Scan(&u.Login, &u.Name, &u.Role, &hash)
	missing := errors.Is(err, pgx.ErrNoRows)
	if missing {
		hash = s.missingUserHash
	} else if err != nil {
		return mentor.User{}, err
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || missing {
		return mentor.User{}, workflow.ErrLogin
	}
	return u, nil
}

// CreateMentor creates an account without replacing an existing login.
func (s *Store) CreateMentor(ctx context.Context, login, name, password string) error {
	name = strings.TrimSpace(name)
	if !mentor.ValidLogin(login) || name == "" || !mentor.ValidText(name, 100) || len(password) < 12 || len(password) > 72 || strings.TrimSpace(password) == "" {
		return mentor.Invalid("нужны логин из 3–40 символов, имя до 100 символов и пароль 12–72 байта")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	result, err := s.db.Exec(ctx, "INSERT INTO users(login,display_name,role,password_hash) VALUES($1,$2,'mentor',$3) ON CONFLICT(login) DO NOTHING", login, name, hash)
	if err == nil && result.RowsAffected() == 0 {
		return workflow.ErrLoginTaken
	}
	return err
}

func (s *Store) CreateTrainee(ctx context.Context, supervisor string, u mentor.User, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `INSERT INTO users(login,display_name,role,supervisor,password_hash) VALUES($1,$2,'trainee',$3,$4)`,
		u.Login, u.Name, supervisor, hash)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return workflow.ErrLoginTaken
	}
	return err
}

func (s *Store) Trainees(ctx context.Context, supervisor string) ([]mentor.User, error) {
	rows, err := s.db.Query(ctx, "SELECT login,display_name,role FROM users WHERE supervisor=$1 ORDER BY display_name,login", supervisor)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[mentor.User])
}

func (s *Store) Trainee(ctx context.Context, supervisor, login string) (mentor.User, error) {
	var u mentor.User
	err := s.db.QueryRow(ctx, `SELECT login,display_name,role FROM users WHERE supervisor=$1 AND login=$2 AND role='trainee'`,
		supervisor, login).Scan(&u.Login, &u.Name, &u.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		err = mentor.ErrNotFound
	}
	return u, err
}

func (s *Store) Create(ctx context.Context, t *mentor.Task) error {
	result, err := s.db.Exec(ctx, `INSERT INTO tasks(id,mentor,trainee,version,updated_at,body) SELECT $1,$2,$3,$4,$5,$6 FROM users WHERE login=$3 AND supervisor=$2 FOR SHARE ON CONFLICT(id) DO NOTHING`,
		t.ID, t.Mentor.Login, t.Trainee.Login, t.Version, t.UpdatedAt, t)
	if err == nil && result.RowsAffected() == 0 {
		return mentor.ErrConflict
	}
	return err
}

func (s *Store) Task(ctx context.Context, login, id string) (*mentor.Task, error) {
	var t mentor.Task
	err := s.db.QueryRow(ctx, "SELECT body FROM tasks WHERE id=$1 AND (mentor=$2 OR trainee=$2)", id, login).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		err = mentor.ErrNotFound
	}
	return &t, err
}

func (s *Store) Progress(ctx context.Context, login string) ([]mentor.Progress, error) {
	rows, err := s.db.Query(ctx, `SELECT body FROM tasks WHERE mentor=$1 OR trainee=$1 ORDER BY updated_at DESC,id`, login)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (mentor.Progress, error) {
		var t mentor.Task
		if err := row.Scan(&t); err != nil {
			return mentor.Progress{}, err
		}
		return t.Progress(), nil
	})
}

// Save and the optional attachment are committed together, never across an AI call.
func (s *Store) Save(ctx context.Context, t *mentor.Task, attachment []byte) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := setTaskAudit(ctx, tx); err != nil {
		return err
	}
	oldVersion := t.Version
	t.Version++
	t.UpdatedAt = time.Now().UTC()
	result, err := tx.Exec(ctx, `UPDATE tasks SET version=$1,updated_at=$2,body=$3 WHERE id=$4 AND version=$5`,
		t.Version, t.UpdatedAt, t, t.ID, oldVersion)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return mentor.ErrConflict
	}
	if attachment != nil {
		doc := t.Documents[len(t.Documents)-1]
		if _, err := tx.Exec(ctx, "INSERT INTO documents(id,task_id,content) VALUES($1,$2,$3)", doc.ID, t.ID, attachment); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) Content(ctx context.Context, taskID, id string) ([]byte, error) {
	var contents []byte
	err := s.db.QueryRow(ctx, "SELECT content FROM documents WHERE task_id=$1 AND id=$2", taskID, id).Scan(&contents)
	if errors.Is(err, pgx.ErrNoRows) {
		err = mentor.ErrNotFound
	}
	return contents, err
}

func (s *Store) History(ctx context.Context, taskID, stage, login string, before int64, limit int) ([]mentor.Turn, error) {
	rows, err := s.db.Query(ctx, `SELECT id,turn FROM conversations WHERE task_id=$1 AND stage=$2 AND login=$3
        AND ($4::bigint=0 OR id<$4) ORDER BY id DESC LIMIT $5`, taskID, stage, login, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (mentor.Turn, error) {
		var turn mentor.Turn
		var id int64
		err := r.Scan(&id, &turn)
		turn.ID = id
		return turn, err
	})
}

func (s *Store) SaveTurn(ctx context.Context, t *mentor.Task, stage, login string, turn *mentor.Turn) error {
	err := s.db.QueryRow(ctx, `INSERT INTO conversations(task_id,stage,login,turn)
        SELECT id,$2,$3,$4::jsonb FROM tasks WHERE id=$1 AND version=$5 RETURNING id`,
		t.ID, stage, login, turn, t.Version).Scan(&turn.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return mentor.ErrConflict
	}
	return err
}
