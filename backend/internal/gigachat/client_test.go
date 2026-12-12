package gigachat

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const goodCompletion = `{"choices":[{"message":{"role":"assistant","content":"Готово"},"finish_reason":"stop"}]}`

var testCredentials = base64.StdEncoding.EncodeToString([]byte("client:secret"))

func writeJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	fmt.Fprint(w, body)
}

func writeToken(w http.ResponseWriter, token string) {
	writeJSON(w, fmt.Sprintf(`{"access_token":%q,"expires_at":%d}`, token, time.Now().Add(time.Hour).UnixMilli()))
}

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	c, err := New(Config{Credentials: testCredentials, OAuthURL: server.URL + "/oauth", BaseURL: server.URL + "/v1/"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.http.CloseIdleConnections)
	return c
}

func complete(c *Client, ctx context.Context) (string, error) {
	return c.Complete(ctx, []Message{{Role: "user", Content: "Проверь деталь"}})
}

func TestCompleteProtocolAndCache(t *testing.T) {
	var oauth, chats atomic.Int32
	var ids sync.Map
	uuid4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Accept") != "application/json" {
			t.Errorf("unexpected request method/accept")
		}
		id := r.Header.Get("RqUID")
		if !uuid4.MatchString(id) {
			t.Errorf("invalid RqUID: %q", id)
		}
		if _, loaded := ids.LoadOrStore(id, true); loaded {
			t.Error("RqUID was reused")
		}
		switch r.URL.Path {
		case "/oauth":
			oauth.Add(1)
			if r.Header.Get("Authorization") != "Basic "+testCredentials || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				t.Error("invalid OAuth headers")
			}
			if err := r.ParseForm(); err != nil || r.PostForm.Get("scope") != "GIGACHAT_API_PERS" {
				t.Error("invalid OAuth form")
			}
			writeToken(w, "token")
		case "/v1/chat/completions":
			chats.Add(1)
			if r.Header.Get("Authorization") != "Bearer token" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("invalid completion headers")
			}
			var request struct {
				Model    string    `json:"model"`
				Messages []Message `json:"messages"`
				Stream   bool      `json:"stream"`
			}
			if json.NewDecoder(r.Body).Decode(&request) != nil || request.Model != "GigaChat" || len(request.Messages) != 1 || request.Messages[0].Content != "Проверь деталь" || request.Stream {
				t.Error("invalid completion payload")
			}
			writeJSON(w, goodCompletion)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	for i := 0; i < 2; i++ {
		if got, err := complete(c, context.Background()); err != nil || got != "Готово" {
			t.Fatalf("Complete = %q, %v", got, err)
		}
	}
	if oauth.Load() != 1 || chats.Load() != 2 {
		t.Fatalf("oauth=%d chats=%d", oauth.Load(), chats.Load())
	}
}

func TestTokenExpiryAnd401Refresh(t *testing.T) {
	for _, mode := range []string{"expiry", "401", "persistent401"} {
		t.Run(mode, func(t *testing.T) {
			var oauth, chats atomic.Int32
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth" {
					n := oauth.Add(1)
					// Also accept the seconds format present in official examples.
					writeJSON(w, fmt.Sprintf(`{"access_token":"token%d","expires_at":%d}`, n, time.Now().Add(time.Hour).Unix()))
					return
				}
				chats.Add(1)
				if mode == "persistent401" || (mode == "401" && r.Header.Get("Authorization") == "Bearer token1") {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				writeJSON(w, goodCompletion)
			})
			_, err := complete(c, context.Background())
			if mode == "persistent401" {
				var status *HTTPError
				if !errors.As(err, &status) || status.StatusCode != 401 {
					t.Fatalf("expected 401 error, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if mode == "expiry" {
				c.mu.Lock()
				c.refreshAt = time.Now().Add(-time.Second)
				c.mu.Unlock()
				if _, err := complete(c, context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			if oauth.Load() != 2 || chats.Load() != 2 {
				t.Fatalf("oauth=%d chats=%d", oauth.Load(), chats.Load())
			}
		})
	}
}

func TestConcurrentCallsShareRefresh(t *testing.T) {
	var oauth atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth" {
			oauth.Add(1)
			time.Sleep(20 * time.Millisecond)
			writeToken(w, "token")
			return
		}
		writeJSON(w, goodCompletion)
	})
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := complete(c, context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if oauth.Load() != 1 {
		t.Fatalf("concurrent refreshes = %d", oauth.Load())
	}
}

func TestConcurrent401UsesNewToken(t *testing.T) {
	var oauth atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth" {
			oauth.Add(1)
			time.Sleep(20 * time.Millisecond)
			writeToken(w, "fresh")
			return
		}
		if r.Header.Get("Authorization") == "Bearer stale" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeJSON(w, goodCompletion)
	})
	c.token, c.refreshAt = "stale", time.Now().Add(time.Hour)
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := complete(c, context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if oauth.Load() != 1 {
		t.Fatalf("concurrent 401s caused %d refreshes", oauth.Load())
	}
}

func TestContextCancellation(t *testing.T) {
	for _, stage := range []string{"oauth", "completion", "body"} {
		t.Run(stage, func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if stage != "oauth" && r.URL.Path == "/oauth" {
					writeToken(w, "token")
					return
				}
				if stage == "body" {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(200)
					w.(http.Flusher).Flush()
				}
				close(entered)
				<-release
			})
			defer close(release)
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { _, err := complete(c, ctx); done <- err }()
			select {
			case <-entered:
			case err := <-done:
				cancel()
				t.Fatalf("request failed before reaching test server: %v", err)
			case <-time.After(5 * time.Second):
				cancel()
				t.Fatal("request did not reach test server")
			}
			if stage == "oauth" {
				waiting, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
				defer stop()
				if _, err := complete(c, waiting); !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("refresh waiter did not respect deadline: %v", err)
				}
			}
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("expected canceled, got %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("cancellation did not stop Complete")
			}
		})
	}
}

func TestHTTPClientTimeout(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		writeToken(w, "token")
	})
	c.http.Timeout = 10 * time.Millisecond
	if _, err := complete(c, context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline, got %v", err)
	}
}

func TestInvalidResponsesAreSafe(t *testing.T) {
	tests := []struct {
		name, stage, body, contentType string
		status                         int
	}{
		{"oauth status", "oauth", "SECRET_BODY", "application/json", 403},
		{"oauth JSON", "oauth", `{"access_token":"SECRET_TOKEN",`, "application/json", 200},
		{"oauth missing token", "oauth", `{"expires_at":9999999999999}`, "application/json", 200},
		{"oauth expired", "oauth", `{"access_token":"SECRET_TOKEN","expires_at":1}`, "application/json", 200},
		{"oauth bad expiry", "oauth", `{"access_token":"SECRET_TOKEN","expires_at":"bad"}`, "application/json", 200},
		{"oauth header injection", "oauth", `{"access_token":"SECRET_TOKEN\r\nX-Test: foo","expires_at":9999999999999}`, "application/json", 200},
		{"completion status", "completion", "SECRET_BODY", "application/json", 429},
		{"wrong content type", "completion", goodCompletion, "text/html", 200},
		{"invalid JSON", "completion", `{"SECRET_BODY":`, "application/json", 200},
		{"trailing JSON", "completion", goodCompletion + `{}`, "application/json", 200},
		{"no choices", "completion", `{}`, "application/json", 200},
		{"null", "completion", `null`, "application/json", 200},
		{"no text", "completion", `{"choices":[{"message":{"role":"assistant"},"finish_reason":"stop"}]}`, "application/json", 200},
		{"wrong role", "completion", `{"choices":[{"message":{"role":"user","content":"SECRET_BODY"},"finish_reason":"stop"}]}`, "application/json", 200},
		{"oversized", "completion", strings.Repeat("x", maxResponseSize+1), "application/json", 200},
	}
	for _, reason := range []string{"length", "blacklist", "function_call", "error", "", "SECRET_REASON"} {
		tests = append(tests, struct {
			name, stage, body, contentType string
			status                         int
		}{"finish " + reason, "completion", fmt.Sprintf(`{"choices":[{"message":{"role":"assistant","content":"SECRET_BODY"},"finish_reason":%q}]}`, reason), "application/json", 200})
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if test.stage == "completion" && r.URL.Path == "/oauth" {
					writeToken(w, "SECRET_TOKEN")
					return
				}
				w.Header().Set("Content-Type", test.contentType)
				w.WriteHeader(test.status)
				fmt.Fprint(w, test.body)
			})
			text, err := complete(c, context.Background())
			if err == nil || text != "" {
				t.Fatalf("expected empty text and error, got %q, %v", text, err)
			}
			for _, secret := range []string{"SECRET", testCredentials, c.oauthURL} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("error leaks sensitive content: %v", err)
				}
			}
		})
	}
}

func TestRedirectsNeverForwardRequests(t *testing.T) {
	for _, stage := range []string{"oauth", "completion"} {
		for _, status := range []int{302, 307, 308} {
			t.Run(fmt.Sprintf("%s-%d", stage, status), func(t *testing.T) {
				var leaked atomic.Int32
				sink := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked.Add(1) }))
				defer sink.Close()
				c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
					if stage == "completion" && r.URL.Path == "/oauth" {
						writeToken(w, "token")
						return
					}
					w.Header().Set("Location", sink.URL+"/SECRET_LOCATION")
					w.WriteHeader(status)
				})
				_, err := complete(c, context.Background())
				var httpErr *HTTPError
				if !errors.As(err, &httpErr) || httpErr.StatusCode != status || leaked.Load() != 0 {
					t.Fatalf("redirect followed or wrong error: %v, forwarded=%d", err, leaked.Load())
				}
			})
		}
	}
}

func TestConfigAndTLS(t *testing.T) {
	c, err := New(Config{Credentials: "Basic " + testCredentials})
	if err != nil {
		t.Fatal(err)
	}
	if c.oauthURL != defaultOAuthURL || c.completionURL != defaultBaseURL+"/chat/completions" || c.scope != "GIGACHAT_API_PERS" || c.model != "GigaChat" || c.credentials != testCredentials {
		t.Fatal("wrong defaults or Basic prefix handling")
	}
	for _, endpoint := range []string{"http://example.com", "https://user:SECRET@example.com", "https://example.com?SECRET", "https://example.com#SECRET", ":bad"} {
		if _, err := New(Config{Credentials: testCredentials, BaseURL: endpoint}); err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Fatalf("invalid endpoint not safely rejected: %q, %v", endpoint, err)
		}
	}
	for _, credentials := range []string{"", "SECRET", testCredentials + "\r\nSECRET"} {
		if _, err := New(Config{Credentials: credentials}); err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Fatalf("invalid credentials not safely rejected: %v", err)
		}
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth" {
			writeToken(w, "token")
			return
		}
		writeJSON(w, goodCompletion)
	}))
	defer server.Close()
	cfg := Config{Credentials: testCredentials, OAuthURL: server.URL + "/oauth", BaseURL: server.URL}
	untrusted, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer untrusted.http.CloseIdleConnections()
	if _, err := complete(untrusted, context.Background()); err == nil {
		t.Fatal("untrusted TLS certificate accepted")
	}
	path := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	cfg.CAFile = path
	trusted, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer trusted.http.CloseIdleConnections()
	if _, err := complete(trusted, context.Background()); err != nil {
		t.Fatalf("additional CA was not trusted: %v", err)
	}
	tlsConfig := trusted.http.Transport.(*http.Transport).TLSClientConfig
	systemRoots, err := x509.SystemCertPool()
	if err != nil {
		t.Fatal(err)
	}
	if tlsConfig.InsecureSkipVerify || tlsConfig.RootCAs == nil || len(tlsConfig.RootCAs.Subjects()) < len(systemRoots.Subjects()) {
		t.Fatal("CA configuration replaced system roots or disabled verification")
	}
	for _, caFile := range []string{path + ".missing", filepath.Join(t.TempDir(), "bad.pem")} {
		if strings.HasSuffix(caFile, "bad.pem") {
			if err := os.WriteFile(caFile, []byte("SECRET_CA"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		cfg.CAFile = caFile
		if _, err := New(cfg); err == nil || strings.Contains(err.Error(), caFile) {
			t.Fatalf("CA error must be safe: %v", err)
		}
	}
}
