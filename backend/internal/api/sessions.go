package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/auth"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
)

const (
	accessCookie  = "users_access_token"
	refreshCookie = "users_refresh_token"
	csrfHeader    = "X-CSRF-Protection"
)

// A custom header forces cross-origin browsers to preflight every mutation,
// including login, refresh, multipart uploads and requests without a body.
func (srv *server) allowREST(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Add("Vary", "Origin")
	origin := r.Header.Get("Origin")
	if origin != "" {
		scheme := "http"
		if secureCookies(r) {
			scheme = "https"
		}
		if len(r.Header.Values("Origin")) != 1 || origin == "null" || (origin != scheme+"://"+r.Host && !slices.Contains(srv.Origins, origin)) {
			fail(w, 403, "forbidden", "источник запроса не разрешён")
			return false
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Last-Event-ID, "+csrfHeader)
		w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return false
		}
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
	default:
		if r.Header.Get(csrfHeader) != "1" {
			fail(w, 403, "forbidden", "требуется заголовок X-CSRF-Protection: 1")
			return false
		}
	}
	return true
}

// Only a direct HTTP development address may omit Secure. Never trust a
// client-controlled X-Forwarded-Proto header to downgrade a production cookie.
func secureCookies(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return !strings.EqualFold(host, "localhost") && !net.ParseIP(strings.Trim(host, "[]")).IsLoopback()
}

func writeCookies(w http.ResponseWriter, r *http.Request, p auth.Pair) {
	set := func(name, path, value string, expires time.Time) {
		age := -1
		if value != "" {
			age = max(1, int(expires.Unix()-time.Now().Unix()))
		} else {
			expires = time.Unix(1, 0).UTC()
		}
		http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: path, MaxAge: age, Expires: expires, HttpOnly: true, Secure: secureCookies(r), SameSite: http.SameSiteLaxMode})
	}
	set(accessCookie, "/api/v1", p.Access, p.AccessExpires)
	set(refreshCookie, "/api/v1/auth", p.Refresh, p.RefreshExpires)
}

type sessionInfo struct {
	User             mentor.User `json:"user"`
	SessionID        string      `json:"session_id"`
	AccessExpiresAt  time.Time   `json:"access_expires_at"`
	RefreshExpiresAt time.Time   `json:"refresh_expires_at"`
}

func sendSession(w http.ResponseWriter, r *http.Request, user mentor.User, id string, p auth.Pair) {
	writeCookies(w, r, p)
	respond(w, 200, sessionInfo{user, id, p.AccessExpires, p.RefreshExpires})
}

func (srv *server) startSession(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	at := now().Truncate(time.Second)
	id := mentor.ID()
	pair, err := srv.Signer.Issue(u.Login, id, at, at.Add(auth.RefreshTTL))
	if err != nil {
		return err
	}
	device := mentor.Short(strings.ToValidUTF8(r.UserAgent(), "?"), 300)
	session := workflow.Session{ID: id, Login: u.Login, CreatedAt: at, ExpiresAt: pair.RefreshExpires, UserAgent: device}
	if err := srv.Store.CreateSession(r.Context(), session, pair.Refresh); err != nil {
		return err
	}
	sendSession(w, r, u, id, pair)
	return nil
}

func readCookie(r *http.Request, name string) string {
	cookies := r.CookiesNamed(name)
	if len(cookies) != 1 {
		return ""
	}
	return cookies[0].Value
}

type sessionKey struct{}

func (srv *server) requireSession(f endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := srv.Signer.Access(readCookie(r, accessCookie))
		if err != nil {
			handleError(w, err)
			return
		}
		u, err := srv.Store.SessionUser(r.Context(), c.Subject, c.SessionID)
		if err == nil {
			ctx := context.WithValue(r.Context(), sessionKey{}, c.SessionID)
			ctx = workflow.WithAudit(ctx, u.Login, taskAction(r))
			err = f(w, r.WithContext(ctx), u)
		}
		if err != nil {
			handleError(w, err)
		}
	}
}

func (srv *server) refresh(w http.ResponseWriter, r *http.Request) {
	old := readCookie(r, refreshCookie)
	c, err := srv.Signer.Refresh(old)
	if err != nil {
		handleError(w, err)
		return
	}
	p, err := srv.Signer.Issue(c.Subject, c.SessionID, now(), c.ExpiresAt.Time)
	if err != nil {
		handleError(w, err)
		return
	}
	user, err := srv.Store.RotateSession(r.Context(), c.Subject, c.SessionID, old, p.Refresh)
	if err != nil {
		if errors.Is(err, workflow.ErrSession) {
			writeCookies(w, r, auth.Pair{})
		}
		handleError(w, err)
		return
	}
	sendSession(w, r, user, c.SessionID, p)
}

func (srv *server) logout(w http.ResponseWriter, r *http.Request) {
	c, err := srv.Signer.Refresh(readCookie(r, refreshCookie))
	if err != nil {
		c, err = srv.Signer.Access(readCookie(r, accessCookie))
	}
	if err == nil {
		if err = srv.Store.RevokeSession(r.Context(), c.Subject, c.SessionID); err != nil && !errors.Is(err, mentor.ErrNotFound) {
			handleError(w, err)
			return
		}
	}
	writeCookies(w, r, auth.Pair{})
	w.WriteHeader(204)
}

func (srv *server) logoutAll(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if err := srv.Store.RevokeAllSessions(r.Context(), u.Login); err != nil {
		return err
	}
	writeCookies(w, r, auth.Pair{})
	w.WriteHeader(204)
	return nil
}

func (srv *server) sessions(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	list, err := srv.Store.Sessions(r.Context(), u.Login)
	if err != nil {
		return err
	}
	for i := range list {
		list[i].Current = list[i].ID == r.Context().Value(sessionKey{})
	}
	respond(w, 200, list)
	return nil
}

func (srv *server) revokeSession(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	id := r.PathValue("id")
	if len(id) != 32 || !mentor.ValidText(id, 32) {
		return mentor.ErrNotFound
	}
	if err := srv.Store.RevokeSession(r.Context(), u.Login, id); err != nil {
		return err
	}
	if id == r.Context().Value(sessionKey{}) {
		writeCookies(w, r, auth.Pair{})
	}
	w.WriteHeader(204)
	return nil
}
