package gigachat

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/llm"
)

func TestCloudRetryRespectsDeadline(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	c, _ := NewCloud("mock-foundation-token")
	c.endpoint = server.URL
	_, err := c.CompleteWithFiles(t.Context(), []Message{{Role: "user", Content: "demo"}}, nil)
	var status *HTTPError
	if !errors.As(err, &status) || status.StatusCode != 429 || count.Load() != 1 {
		t.Fatal(err, count.Load())
	}
}

func TestCloudRetryLimit(t *testing.T) {
	for _, limited := range []int32{1, 3} {
		var count atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if count.Add(1) <= limited {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(429)
				return
			}
			writeJSON(w, goodCompletion)
		}))
		defer server.Close()
		c, _ := NewCloud("mock-foundation-token")
		c.endpoint = server.URL
		reply, err := c.CompleteWithFiles(t.Context(), []Message{{Role: "user", Content: "demo"}}, nil)
		var status *HTTPError
		if limited == 1 && (err != nil || reply != "Готово" || count.Load() != 2) {
			t.Fatal(reply, err, count.Load())
		}
		if limited == 3 && (!errors.As(err, &status) || status.StatusCode != 429 || count.Load() != 3) {
			t.Fatal(err, count.Load())
		}
	}
}

func TestCloudOnlyUsesSelectedFreeModel(t *testing.T) {
	const key = "mock-foundation-token"
	cloud, err := NewCloud(key)
	if err != nil {
		t.Fatal(err)
	}
	var count atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+key {
			t.Errorf("wrong endpoint or credentials header")
		}
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) != 1 {
			t.Errorf("invalid request: %v", err)
			w.WriteHeader(400)
			return
		}
		if body.Model != "GigaChat/GigaChat-4-708B-A41" {
			t.Error("unexpected model")
		}
		switch count.Add(1) {
		case 1:
			if string(body.Messages[0].Content) != `"demo"` {
				t.Error("wrong text payload")
			}
		case 2:
			var content []cloudContent
			expected := "data:image/png;base64," + base64.StdEncoding.EncodeToString(sampleFiles()[0].Data)
			if json.Unmarshal(body.Messages[0].Content, &content) != nil || len(content) != 3 || content[2].Image == nil || content[2].Image.URL != expected {
				t.Error("wrong image payload")
			}
		default:
			t.Error("unexpected network request")
		}
		writeJSON(w, goodCompletion)
	}))
	defer remote.Close()
	cloud.endpoint = remote.URL + "/v1/chat/completions"
	messages := []Message{{Role: "user", Content: "demo"}}
	if result, err := cloud.CompleteWithFiles(t.Context(), messages, nil); err != nil || result != "Готово" {
		t.Fatalf("text: %q, %v", result, err)
	}
	if result, err := cloud.CompleteWithFiles(t.Context(), messages, sampleFiles()[:1]); err != nil || result != "Готово" {
		t.Fatalf("image: %q, %v", result, err)
	}
	if _, err := cloud.CompleteWithFiles(t.Context(), messages, sampleFiles()[2:]); !errors.Is(err, llm.ErrUnsupportedEvidence) {
		t.Fatal(err)
	}
	if count.Load() != 2 || cloud.SupportsFile("application/pdf") {
		t.Fatal("unsupported file reached server")
	}
}
