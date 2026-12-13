package api

import (
	"net/http"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func (srv *server) knowledge(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if !mentor.ValidText(q, 300) {
		return mentor.Invalid("поисковый запрос должен быть не длиннее 300 символов")
	}
	articles, err := srv.Store.Knowledge(r.Context(), u.Login, q)
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, articles)
	return nil
}

func (srv *server) createKnowledge(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	var in mentor.KnowledgeInput
	if err := decode(r, &in); err != nil {
		return err
	}
	article, err := mentor.NewKnowledgeArticle(in, u, now())
	if err != nil {
		return err
	}
	if err := srv.Store.CreateKnowledge(r.Context(), u.Login, article); err != nil {
		return err
	}
	respond(w, http.StatusCreated, article)
	return nil
}

func (srv *server) updateKnowledge(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	var in struct {
		revision
		mentor.KnowledgeInput
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	article, err := srv.Store.KnowledgeArticle(r.Context(), u.Login, r.PathValue("article"))
	if err != nil {
		return err
	}
	if err := article.Update(in.KnowledgeInput, u, in.Version, now()); err != nil {
		return err
	}
	if err := srv.Store.UpdateKnowledge(r.Context(), u.Login, article); err != nil {
		return err
	}
	respond(w, http.StatusOK, article)
	return nil
}
