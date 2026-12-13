package api

import (
	"io"
	"net/http"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

// MCP credentials are issued using a browser session, never another MCP token.
func (srv *server) rotateMCPToken(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	if err := emptyMCPTokenBody(r); err != nil {
		return err
	}
	expires := now().Add(30 * 24 * time.Hour)
	token, err := srv.Store.RotateMCPToken(r.Context(), u.Login, expires)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusCreated, struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}{token, expires})
	return nil
}

func (srv *server) revokeMCPToken(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	if err := emptyMCPTokenBody(r); err != nil {
		return err
	}
	if err := srv.Store.RevokeMCPToken(r.Context(), u.Login); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func emptyMCPTokenBody(r *http.Request) error {
	if r.Body == nil {
		return nil
	}
	var b [1]byte
	n, err := io.ReadFull(r.Body, b[:])
	if n != 0 || err != io.EOF {
		return errBody
	}
	return nil
}
