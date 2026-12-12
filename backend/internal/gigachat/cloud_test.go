package gigachat

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/llm"
)

func TestCloudOnlyUsesSelectedFreeTextModel(t *testing.T) {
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
		count.Add(1)
		if body.Model != "GigaChat/GigaChat-4-708B-A41" || string(body.Messages[0].Content) != `"demo"` {
			t.Error("wrong text payload")
		}
		writeJSON(w, goodCompletion)
	}))
	defer remote.Close()
	cloud.endpoint = remote.URL + "/v1/chat/completions"
	messages := []Message{{Role: "user", Content: "demo"}}
	if result, err := cloud.CompleteWithFiles(t.Context(), messages, nil); err != nil || result != "Готово" {
		t.Fatalf("text: %q, %v", result, err)
	}
	if _, err := cloud.CompleteWithFiles(t.Context(), messages, sampleFiles()[:1]); !errors.Is(err, llm.ErrUnsupportedEvidence) {
		t.Fatal(err)
	}
	if count.Load() != 1 || cloud.SupportsBinary() {
		t.Fatal("unsupported file reached server")
	}
}
