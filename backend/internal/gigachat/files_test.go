package gigachat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func sampleFiles() []File {
	return []File{
		{Name: "Схема.png", ContentType: "image/png", Data: []byte("\x89PNG\r\n\x1a\nPNG_CONTENT")},
		{Name: "detail.jpg", ContentType: "image/jpeg", Data: []byte("\xff\xd8\xffJPEG_CONTENT")},
		{Name: "assignment.pdf", ContentType: "application/pdf", Data: []byte("%PDF-1.7\nPDF_CONTENT")},
	}
}

func TestCompleteWithFilesProtocol(t *testing.T) {
	files := sampleFiles()
	var uploaded, deleted atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth" {
			writeToken(w, "token")
			return
		}
		if r.Header.Get("Authorization") != "Bearer token" || r.Method != "POST" || r.Header.Get("RqUID") == "" {
			t.Error("invalid file request headers")
		}
		switch {
		case r.URL.Path == "/v1/files":
			i := int(uploaded.Add(1)) - 1
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			defer r.MultipartForm.RemoveAll()
			if r.FormValue("purpose") != "general" {
				t.Error("file purpose must be general")
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			defer file.Close()
			data, _ := io.ReadAll(file)
			if i >= len(files) || header.Filename != files[i].Name || header.Header.Get("Content-Type") != files[i].ContentType || string(data) != string(files[i].Data) {
				t.Error("multipart file content differs")
			}
			writeJSON(w, fmt.Sprintf(`{"id":"file-%d"}`, i))
		case r.URL.Path == "/v1/chat/completions":
			var request struct {
				Messages     []apiMessage `json:"messages"`
				FunctionCall string       `json:"function_call"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			if request.FunctionCall != "auto" || len(request.Messages) != 4 {
				t.Error("PDF requires auto document reading and one user message per attachment")
			}
			var attachments []string
			for _, message := range request.Messages {
				if len(message.Attachments) > 0 {
					if message.Role != "user" || len(message.Attachments) != 1 {
						t.Error("each attachment must be in its own user message")
					}
					attachments = append(attachments, message.Attachments...)
				}
			}
			if strings.Join(attachments, ",") != "file-0,file-1,file-2" || request.Messages[1].Content != "Проверь схему по заданию" {
				t.Error("attachments or original prompt missing")
			}
			writeJSON(w, goodCompletion)
		case strings.HasSuffix(r.URL.Path, "/delete"):
			if r.URL.Path != fmt.Sprintf("/v1/files/file-%d/delete", deleted.Add(1)-1) {
				t.Error("wrong delete endpoint")
			}
			// The official delete endpoint documents only HTTP 200, no JSON body.
			w.WriteHeader(200)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	messages := []Message{{Role: "system", Content: "Проверь работу стажёра"}, {Role: "user", Content: "Проверь схему по заданию"}}
	text, err := c.CompleteWithFiles(context.Background(), messages, files)
	if err != nil || text != "Готово" || uploaded.Load() != 3 || deleted.Load() != 3 {
		t.Fatalf("reply=%q error=%v uploaded=%d deleted=%d", text, err, uploaded.Load(), deleted.Load())
	}
	if messages[1].Content != "Проверь схему по заданию" {
		t.Fatal("caller messages mutated")
	}
}

func TestCompleteWithoutFilesUsesTextAPI(t *testing.T) {
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth" {
			writeToken(w, "token")
			return
		}
		if r.URL.Path != "/v1/chat/completions" {
			t.Error("unexpected file API call")
		}
		calls.Add(1)
		writeJSON(w, goodCompletion)
	})
	if _, err := c.CompleteWithFiles(context.Background(), []Message{{Role: "user", Content: "Проверь"}}, nil); err != nil || calls.Load() != 1 {
		t.Fatalf("no-files completion failed: %v", err)
	}
}

func TestFilesRejectedBeforeNetwork(t *testing.T) {
	large := make([]byte, maxFileSize)
	copy(large, "%PDF-1.7\n")
	valid := sampleFiles()[0]
	tests := []struct {
		name  string
		files []File
	}{
		{"too many", make([]File, 9)},
		{"empty", []File{{Name: "empty.pdf"}}},
		{"large", []File{{Name: "large.pdf", Data: append(large, 0)}}},
		{"total", []File{{Name: "a.pdf", Data: large}, {Name: "b.pdf", Data: large}, {Name: "c.pdf", Data: large}, valid}},
		{"unsupported", []File{{Name: "SECRET.exe", Data: []byte("SECRET_DATA")}}},
		{"mismatched type", []File{{Name: "SECRET.png", ContentType: "application/pdf", Data: valid.Data}}},
		{"path", []File{{Name: "../SECRET.png", Data: valid.Data}}},
		{"windows path", []File{{Name: `C:\SECRET.png`, Data: valid.Data}}},
		{"header injection", []File{{Name: "SECRET\r\nX-Foo: bar", Data: valid.Data}}},
	}
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(500) })
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := c.CompleteWithFiles(context.Background(), []Message{{Role: "user", Content: "Проверь"}}, test.files)
			if err == nil || strings.Contains(err.Error(), "SECRET") || calls.Load() != 0 {
				t.Fatalf("invalid file reached network or leaked: %v, calls=%d", err, calls.Load())
			}
		})
	}
	if _, err := c.CompleteWithFiles(context.Background(), []Message{{Role: "system", Content: "No user"}}, []File{valid}); err == nil || calls.Load() != 0 {
		t.Fatalf("missing user message not rejected: %v", err)
	}
}

func TestFileCleanupOnErrorsAndCancellation(t *testing.T) {
	for _, failure := range []string{"second upload", "completion", "canceled", "deletion", "both"} {
		t.Run(failure, func(t *testing.T) {
			var uploaded, deleted atomic.Int32
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			release := make(chan struct{})
			defer close(release)
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/oauth":
					writeToken(w, "token")
				case r.URL.Path == "/v1/files":
					n := uploaded.Add(1)
					if failure == "second upload" && n == 2 {
						w.WriteHeader(500)
						fmt.Fprint(w, "SECRET_BODY")
						return
					}
					writeJSON(w, fmt.Sprintf(`{"id":"file-%d"}`, n))
				case r.URL.Path == "/v1/chat/completions":
					if failure == "canceled" {
						cancel()
						<-release
						return
					}
					if failure == "completion" || failure == "both" {
						w.WriteHeader(422)
						return
					}
					writeJSON(w, goodCompletion)
				case strings.HasSuffix(r.URL.Path, "/delete"):
					deleted.Add(1)
					if failure == "deletion" || failure == "both" {
						w.WriteHeader(503)
						fmt.Fprint(w, "SECRET_BODY")
						return
					}
					w.WriteHeader(200)
				}
			})
			text, err := c.CompleteWithFiles(ctx, []Message{{Role: "user", Content: "Проверь"}}, sampleFiles()[:2])
			wantDeletes := int32(2)
			if failure == "second upload" {
				wantDeletes = 1
			}
			if err == nil || text != "" || deleted.Load() != wantDeletes || strings.Contains(err.Error(), "SECRET") {
				t.Fatalf("reply=%q error=%v deleted=%d", text, err, deleted.Load())
			}
			if failure == "canceled" && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation was lost: %v", err)
			}
			if failure == "deletion" || failure == "both" {
				var cleanup *CleanupError
				if !errors.As(err, &cleanup) || cleanup.Failed != 2 {
					t.Fatalf("cleanup failure missing: %v", err)
				}
			}
		})
	}
}

func TestUnsafeFileIDsNeverBecomePaths(t *testing.T) {
	for _, id := range []string{"", "../SECRET", "x/delete?SECRET", "a%2fb", "https://SECRET", strings.Repeat("a", 129)} {
		t.Run(fmt.Sprintf("id-length-%d", len(id)), func(t *testing.T) {
			var otherCalls atomic.Int32
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/oauth":
					writeToken(w, "token")
				case "/v1/files":
					body, _ := json.Marshal(map[string]string{"id": id})
					writeJSON(w, string(body))
				default:
					otherCalls.Add(1)
					w.WriteHeader(500)
				}
			})
			_, err := c.CompleteWithFiles(context.Background(), []Message{{Role: "user", Content: "Проверь"}}, sampleFiles()[:1])
			if err == nil || strings.Contains(err.Error(), "SECRET") || otherCalls.Load() != 0 {
				t.Fatalf("unsafe id used or leaked: %v calls=%d", err, otherCalls.Load())
			}
		})
	}
}

func TestFileUploadAndDeleteRefresh401(t *testing.T) {
	var oauth, uploads, deletes atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/oauth":
			writeToken(w, fmt.Sprintf("token%d", oauth.Add(1)))
		case r.URL.Path == "/v1/files":
			if uploads.Add(1) == 1 {
				w.WriteHeader(401)
				return
			}
			writeJSON(w, `{"id":"safe-id"}`)
		case strings.HasSuffix(r.URL.Path, "/delete"):
			if deletes.Add(1) == 1 {
				w.WriteHeader(401)
				return
			}
			w.WriteHeader(200)
		default:
			writeJSON(w, goodCompletion)
		}
	})
	if _, err := c.CompleteWithFiles(context.Background(), []Message{{Role: "user", Content: "Проверь"}}, sampleFiles()[:1]); err != nil {
		t.Fatal(err)
	}
	if oauth.Load() != 3 || uploads.Load() != 2 || deletes.Load() != 2 {
		t.Fatalf("wrong 401 retries: oauth=%d uploads=%d deletes=%d", oauth.Load(), uploads.Load(), deletes.Load())
	}
}

func TestFileSizeBoundariesAndTypeInference(t *testing.T) {
	pdf := make([]byte, maxFileSize)
	copy(pdf, "%PDF-1.7\n")
	files := []File{{Name: "a.pdf", Data: pdf}, {Name: "b.pdf", Data: pdf}, {Name: "c.pdf", Data: pdf}}
	if types, err := validateFiles(files); err != nil || len(types) != 3 || types[0] != "application/pdf" {
		t.Fatalf("exact 8/24 MiB boundaries or type inference failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("canceled request reached network") })
	start := time.Now()
	if _, err := c.CompleteWithFiles(ctx, []Message{{Role: "user", Content: "Проверь"}}, sampleFiles()[:1]); !errors.Is(err, context.Canceled) || time.Since(start) > time.Second {
		t.Fatalf("canceled file request not stopped: %v", err)
	}
}
