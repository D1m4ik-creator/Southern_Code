package api

import (
	"net/http"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func (s *server) nextHint(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		revision
		Field string `json:"field"`
	}
	return s.change(w, r, u, mentor.Trainee, &in, &in.revision, func(t *mentor.Task, stage *mentor.Stage) error {
		return t.NextHint(stage, in.Field)
	})
}
