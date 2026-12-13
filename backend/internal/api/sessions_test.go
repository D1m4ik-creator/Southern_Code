package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
)

type browserSession struct {
	info            sessionInfo
	access, refresh string
}

func (w *webTest) browserRequest(method, path string, session browserSession, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "https://api.example.test"+apiPrefix+path, bytes.NewReader(body))
	req.Header.Set("Origin", "https://api.example.test")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Browser test")
	webCredentials(req, session.access)
	if session.refresh != "" && strings.HasPrefix(path, "/auth/") {
		req.AddCookie(&http.Cookie{Name: refreshCookie, Value: session.refresh})
	}
	rr := httptest.NewRecorder()
	w.handler.ServeHTTP(rr, req)
	return rr
}

func (w *webTest) browserLogin(login string) browserSession {
	w.Helper()
	data, _ := json.Marshal(map[string]string{"login": login, "password": "testing-" + login})
	session := w.readSession(w.browserRequest("POST", "/auth/login", browserSession{}, data))
	if session.info.User.Login != login {
		w.Fatal("wrong session owner")
	}
	return session
}

func (w *webTest) readSession(rr *httptest.ResponseRecorder) browserSession {
	w.Helper()
	var s browserSession
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &s.info) != nil || len(s.info.SessionID) != 32 || rr.Header().Get("Cache-Control") != "no-store" {
		w.Fatalf("invalid session response: %d", rr.Code)
	}
	for _, c := range rr.Result().Cookies() {
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Domain != "" || c.MaxAge <= 0 || strings.Count(c.Value, ".") != 2 || strings.Contains(rr.Body.String(), c.Value) {
			w.Fatal("cookie security or token exposure")
		}
		switch c.Name {
		case accessCookie:
			s.access = c.Value
			if c.Path != "/api/v1" || !c.Expires.Equal(s.info.AccessExpiresAt) || c.MaxAge > 900 {
				w.Fatal("access scope/lifetime")
			}
		case refreshCookie:
			s.refresh = c.Value
			if c.Path != "/api/v1/auth" || !c.Expires.Equal(s.info.RefreshExpiresAt) || c.MaxAge > 30*86400 {
				w.Fatal("refresh scope/lifetime")
			}
		default:
			w.Fatal("unexpected cookie")
		}
	}
	if s.access == "" || s.refresh == "" || s.refresh == s.access {
		w.Fatal("missing session credentials")
	}
	return s
}

func TestRefreshRotationAndReuse(t *testing.T) {
	w := setup(t)
	first := w.browserLogin("mentor")
	if time.Until(first.info.AccessExpiresAt) < 14*time.Minute || time.Until(first.info.RefreshExpiresAt) < 29*24*time.Hour {
		t.Fatal("short lifetime")
	}
	for _, bad := range []string{"", first.access, first.refresh + "a"} {
		if w.browserRequest("POST", "/auth/refresh", browserSession{refresh: bad}, nil).Code != 401 {
			t.Fatal("invalid refresh accepted")
		}
	}
	for _, bad := range []string{"", first.refresh, first.access + "a"} {
		w.request("GET", apiPrefix+"/me", bad, nil, 401, nil)
	}
	// Refresh works after the browser has dropped its expired access cookie.
	next := w.readSession(w.browserRequest("POST", "/auth/refresh", browserSession{refresh: first.refresh}, nil))
	if next.info.SessionID != first.info.SessionID || !next.info.RefreshExpiresAt.Equal(first.info.RefreshExpiresAt) || first.access == next.access || first.refresh == next.refresh {
		t.Fatal("rotation did not preserve session or replace both credentials")
	}
	w.request("GET", apiPrefix+"/me", next.access, nil, 200, nil)
	if w.browserRequest("POST", "/auth/refresh", first, nil).Code != 401 {
		t.Fatal("accepted replay")
	}
	w.request("GET", apiPrefix+"/me", next.access, nil, 401, nil)
	if w.browserRequest("POST", "/auth/refresh", next, nil).Code != 401 {
		t.Fatal("replay did not revoke session")
	}
	w.request("GET", apiPrefix+"/me", w.mentorToken, nil, 200, nil)
}

func TestRefreshConcurrent(t *testing.T) {
	w := setup(t)
	s := w.browserLogin("trainee")
	results := make(chan *httptest.ResponseRecorder, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() { results <- w.browserRequest("POST", "/auth/refresh", s, nil) })
	}
	group.Wait()
	close(results)
	var codes []int
	for result := range results {
		codes = append(codes, result.Code)
		if result.Code == 200 {
			w.request("GET", apiPrefix+"/me", w.readSession(result).access, nil, 401, nil)
		}
	}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{200, 401}) {
		t.Fatalf("concurrent rotation %v", codes)
	}
}

func TestSessionManagement(t *testing.T) {
	w := setup(t)
	a, b := w.browserLogin("mentor"), w.browserLogin("mentor")
	var list []workflow.Session
	w.request("GET", apiPrefix+"/auth/sessions", a.access, nil, 200, &list)
	if len(list) != 3 {
		t.Fatal("missing devices")
	}
	for _, s := range list {
		if s.Current != (s.ID == a.info.SessionID) || s.UserAgent != "Browser test" {
			t.Fatal("wrong device")
		}
	}
	path := "/auth/sessions/" + b.info.SessionID
	w.request("DELETE", apiPrefix+path, w.traineeToken, nil, 404, nil)
	rr := w.browserRequest("DELETE", path, a, nil)
	if rr.Code != 204 || len(rr.Result().Cookies()) != 0 {
		t.Fatal("revocation cleared another browser")
	}
	w.request("GET", apiPrefix+"/me", b.access, nil, 401, nil)
	if w.browserRequest("POST", "/auth/refresh", b, nil).Code != 401 {
		t.Fatal("revoked refresh accepted")
	}
	assertCleared(t, w.browserRequest("DELETE", "/auth/sessions/"+a.info.SessionID, a, nil))
	w.request("GET", apiPrefix+"/me", a.access, nil, 401, nil)
	a = w.browserLogin("mentor")
	assertCleared(t, w.browserRequest("POST", "/auth/logout", browserSession{refresh: a.refresh}, nil))
	assertCleared(t, w.browserRequest("POST", "/auth/logout", browserSession{}, nil))
	w.request("GET", apiPrefix+"/me", a.access, nil, 401, nil)
	b = w.browserLogin("mentor")
	assertCleared(t, w.browserRequest("POST", "/auth/logout-all", b, nil))
	w.request("GET", apiPrefix+"/me", w.mentorToken, nil, 401, nil)
	w.request("GET", apiPrefix+"/me", b.access, nil, 401, nil)
	w.request("GET", apiPrefix+"/me", w.traineeToken, nil, 200, nil)
}

func assertCleared(t *testing.T, rr *httptest.ResponseRecorder) {
	t.Helper()
	cookies := rr.Result().Cookies()
	if rr.Code != 204 || len(cookies) != 2 {
		t.Fatal("missing cookie deletion")
	}
	for _, c := range cookies {
		if c.MaxAge >= 0 || c.Value != "" || !c.HttpOnly || !c.Secure || !c.Expires.Before(time.Now()) {
			t.Fatal("bad deletion")
		}
	}
}

func TestWebOriginPolicy(t *testing.T) {
	srv := New(Config{Origins: []string{"http://localhost:5173"}, Signer: testSigner(t)})
	for _, path := range []string{"/auth/login", "/auth/refresh", "/auth/logout", "/tasks/test/files", "/auth/logout-all"} {
		for _, origin := range []string{"", "http://localhost:5173", "https://untrusted.invalid", "null"} {
			req := httptest.NewRequest("POST", apiPrefix+path, nil)
			if origin != "" {
				req.Header.Set("Origin", origin)
			}
			if origin == "https://untrusted.invalid" || origin == "null" {
				req.Header.Set(csrfHeader, "1")
			}
			rr := httptest.NewRecorder()
			srv.ServeHTTP(rr, req)
			if rr.Code != 403 {
				t.Fatalf("CSRF %s %s: %d", path, origin, rr.Code)
			}
		}
	}
	req := httptest.NewRequest("OPTIONS", apiPrefix+"/tasks", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != 204 || rr.Header().Get("Access-Control-Allow-Credentials") != "true" || !strings.Contains(rr.Header().Get("Access-Control-Allow-Headers"), csrfHeader) {
		t.Fatal("cookie preflight")
	}
	for host, want := range map[string]bool{"http://localhost:18080": false, "http://127.0.0.1": false, "https://localhost": true, "http://api.example.org": true} {
		if secureCookies(httptest.NewRequest("GET", host, nil)) != want {
			t.Fatal(host)
		}
	}
}
