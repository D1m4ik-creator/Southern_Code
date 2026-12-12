package api

import (
	"net/http"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func (srv *server) contacts(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	users, err := srv.Store.Contacts(r.Context(), u.Login)
	if err != nil {
		return err
	}
	respond(w, 200, users)
	return nil
}

func (srv *server) messages(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	after, err := number(r, "after", 0, 1<<63-1)
	if err != nil {
		return err
	}
	limit, err := number(r, "limit", 50, 100)
	if err != nil {
		return err
	}
	messages, err := srv.Store.Messages(r.Context(), u.Login, r.PathValue("login"), after, int(limit))
	if err != nil {
		return err
	}
	respond(w, 200, messages)
	return nil
}

func (srv *server) sendMessage(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		Text string `json:"text"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	text := strings.TrimSpace(in.Text)
	if text == "" || !mentor.ValidText(text, 4000) {
		return mentor.Invalid("укажите сообщение до 4000 символов")
	}
	msg, err := srv.Store.Send(r.Context(), u.Login, r.PathValue("login"), text)
	if err != nil {
		return err
	}
	respond(w, 201, msg)
	return nil
}
