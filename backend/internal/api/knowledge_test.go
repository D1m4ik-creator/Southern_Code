package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

type knowledgeRepository struct {
	Repository
	login string
	query string
}

func (repo *knowledgeRepository) Knowledge(_ context.Context, login, query string) ([]mentor.KnowledgeArticle, error) {
	repo.login, repo.query = login, query
	return []mentor.KnowledgeArticle{}, nil
}

func TestKnowledgeReadPassesAuthenticatedScope(t *testing.T) {
	repo := &knowledgeRepository{}
	srv := &server{Config: Config{Store: repo}}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/knowledge?q=%20допуск%20&mentor=another", nil)
	if err := srv.knowledge(w, r, mentor.User{Login: "trainee", Role: mentor.Trainee}); err != nil {
		t.Fatal(err)
	}
	if repo.login != "trainee" || repo.query != "допуск" || w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("incorrect search scope or response: %+v, %d %s", repo, w.Code, w.Body.String())
	}
}

func TestKnowledgeWriteRequiresMentorBeforeDecode(t *testing.T) {
	srv := &server{}
	for _, handler := range []endpoint{srv.createKnowledge, srv.updateKnowledge} {
		r := httptest.NewRequest("POST", "/knowledge", strings.NewReader("broken JSON"))
		if err := handler(httptest.NewRecorder(), r, mentor.User{Login: "trainee", Role: mentor.Trainee}); !errors.Is(err, mentor.ErrForbidden) {
			t.Fatalf("expected role rejection, got %v", err)
		}
	}
}
