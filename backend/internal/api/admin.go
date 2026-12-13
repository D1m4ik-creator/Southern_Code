package api

import (
	"net/http"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func (s *server) accounts(w http.ResponseWriter, r *http.Request, _ mentor.User) error {
	users, err := s.Store.Accounts(r.Context())
	if err == nil {
		respond(w, 200, users)
	}
	return err
}

func (s *server) addAccount(w http.ResponseWriter, r *http.Request, _ mentor.User) error {
	var in struct {
		mentor.Account
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if err := s.Store.AddAccount(r.Context(), in.Account, in.Password); err != nil {
		return err
	}
	respond(w, 201, in.Account)
	return nil
}

func (s *server) editAccount(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		Name     *string `json:"name"`
		Password *string `json:"password"`
	}
	if r.PathValue("login") == u.Login {
		return mentor.ErrForbidden
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	a, err := s.Store.EditAccount(r.Context(), r.PathValue("login"), in.Name, in.Password)
	if err == nil {
		respond(w, 200, a)
	}
	return err
}

func (s *server) assignMentor(w http.ResponseWriter, r *http.Request, _ mentor.User) error {
	var in struct {
		Mentor string `json:"mentor"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	a, err := s.Store.AssignMentor(r.Context(), r.PathValue("login"), in.Mentor)
	if err == nil {
		respond(w, 200, a)
	}
	return err
}
