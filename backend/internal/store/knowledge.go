package store

import (
	"context"
	"errors"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/jackc/pgx/v5"
)

// Access is derived from the current user relationship, never a caller-supplied group.
func (s *Store) Knowledge(ctx context.Context, login, q string) ([]mentor.KnowledgeArticle, error) {
	q = strings.TrimSpace(q)
	if !mentor.ValidText(q, 300) {
		return nil, mentor.ErrInvalid
	}
	rows, err := s.db.Query(ctx, `SELECT a.body FROM knowledge_articles a JOIN users u ON u.login=$1
		WHERE a.mentor=CASE WHEN u.role='mentor' THEN u.login ELSE u.supervisor END
		AND ($2='' OR strpos(lower(a.body->>'title'),lower($2))>0
		OR strpos(lower(a.body->>'content'),lower($2))>0
		OR EXISTS (SELECT 1 FROM jsonb_array_elements(a.body->'sources') src
			WHERE strpos(lower(src->>'title'),lower($2))>0
			   OR strpos(lower(src->>'reference'),lower($2))>0
			   OR strpos(lower(src->>'url'),lower($2))>0))
		ORDER BY a.updated_at DESC,a.id`, login, q)
	if err != nil {
		return nil, err
	}
	articles, err := pgx.CollectRows(rows, pgx.RowTo[mentor.KnowledgeArticle])
	if articles == nil && err == nil {
		articles = []mentor.KnowledgeArticle{}
	}
	return articles, err
}

func (s *Store) KnowledgeArticle(ctx context.Context, login, id string) (mentor.KnowledgeArticle, error) {
	var article mentor.KnowledgeArticle
	err := s.db.QueryRow(ctx, `SELECT a.body FROM knowledge_articles a JOIN users u ON u.login=$1
		WHERE a.id=$2 AND a.mentor=CASE WHEN u.role='mentor' THEN u.login ELSE u.supervisor END`, login, id).Scan(&article)
	if errors.Is(err, pgx.ErrNoRows) {
		err = mentor.ErrNotFound
	}
	return article, err
}

func (s *Store) CreateKnowledge(ctx context.Context, login string, article mentor.KnowledgeArticle) error {
	if article.Mentor != login || article.Version != 1 || article.ID == "" {
		return mentor.ErrInvalid
	}
	if err := article.KnowledgeInput.Validate(); err != nil {
		return err
	}
	result, err := s.db.Exec(ctx, `INSERT INTO knowledge_articles(id,mentor,version,updated_at,body)
		SELECT $1,login,$3,$4,$5 FROM users WHERE login=$2 AND role='mentor'`,
		article.ID, login, article.Version, article.UpdatedAt, article)
	if err == nil && result.RowsAffected() == 0 {
		return mentor.ErrForbidden
	}
	return err
}

func (s *Store) UpdateKnowledge(ctx context.Context, login string, article mentor.KnowledgeArticle) error {
	if article.Mentor != login || article.Version < 2 {
		return mentor.ErrInvalid
	}
	if err := article.KnowledgeInput.Validate(); err != nil {
		return err
	}
	result, err := s.db.Exec(ctx, `UPDATE knowledge_articles a SET version=$3,updated_at=$4,body=$5
		FROM users u WHERE a.id=$1 AND a.mentor=$2 AND u.login=$2 AND u.role='mentor' AND a.version=$3-1`,
		article.ID, login, article.Version, article.UpdatedAt, article)
	if err != nil || result.RowsAffected() > 0 {
		return err
	}
	// Avoid revealing another group's article while distinguishing stale edits.
	if _, err := s.KnowledgeArticle(ctx, login, article.ID); err != nil {
		return err
	}
	return mentor.ErrConflict
}
