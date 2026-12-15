package gigachat

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/llm"
)

const cloudEndpoint = "https://foundation-models.api.cloud.ru/v1/chat/completions"
const cloudGigaChat = "GigaChat/GigaChat-4-708B-A41"

// Cloud uses the Foundation Models protocol with one fixed model and no fallback.
type Cloud struct {
	key, endpoint string
	client        *Client
}

func NewCloud(key string) (*Cloud, error) {
	key = strings.TrimSpace(key)
	if len(key) < 16 || len(key) > 512 || strings.ContainsAny(key, " \t\r\n") {
		return nil, errors.New("CLOUDRU_API_KEY has an invalid format")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSHandshakeTimeout = 10 * time.Second
	return &Cloud{key: key, endpoint: cloudEndpoint,
		client: &Client{http: &http.Client{
			Transport: transport, Timeout: requestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}}}, nil
}

func (*Cloud) SupportsFile(contentType string) bool {
	return contentType == "image/png" || contentType == "image/jpeg"
}

type cloudContent struct {
	Type  string      `json:"type"`
	Text  string      `json:"text,omitempty"`
	Image *cloudImage `json:"image_url,omitempty"`
}

type cloudImage struct {
	URL string `json:"url"`
}

func (c *Cloud) CompleteWithFiles(ctx context.Context, messages []Message, files []File) (string, error) {
	if err := validateMessages(messages); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	type wireMessage struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	}
	wire := make([]wireMessage, len(messages))
	for i, m := range messages {
		wire[i] = wireMessage{Role: m.Role, Content: m.Content}
	}
	if len(files) > 0 {
		types, err := validateFiles(files)
		if err != nil {
			return "", err
		}
		last := &wire[len(wire)-1]
		if last.Role != "user" {
			return "", errors.New("cloud.ru: image evidence requires a user message")
		}
		content := []cloudContent{{Type: "text", Text: messages[len(messages)-1].Content}}
		for i, f := range files {
			if !c.SupportsFile(types[i]) {
				return "", llm.ErrUnsupportedEvidence
			}
			content = append(content, cloudContent{Type: "text", Text: "Имя вложения: " + f.Name},
				cloudContent{Type: "image_url", Image: &cloudImage{URL: "data:" + types[i] + ";base64," + base64.StdEncoding.EncodeToString(f.Data)}})
		}
		last.Content = content
	}
	payload, err := json.Marshal(struct {
		Model       string        `json:"model"`
		Messages    []wireMessage `json:"messages"`
		MaxTokens   int           `json:"max_tokens"`
		Temperature float64       `json:"temperature"`
	}{cloudGigaChat, wire, 3000, 0.2})
	if err != nil {
		return "", errors.New("cloud.ru: cannot encode messages")
	}
	var result completion
	for attempt := 0; ; attempt++ {
		err = c.client.request(ctx, "cloud_completion", c.endpoint, "Bearer "+c.key, "application/json", payload, &result)
		var status *HTTPError
		if attempt >= 2 || !errors.As(err, &status) || status.StatusCode != http.StatusTooManyRequests {
			break
		}
		delay := time.Duration(10<<attempt) * time.Second
		if n, parseErr := strconv.ParseUint(status.RetryAfter, 10, 32); parseErr == nil {
			delay = time.Duration(n) * time.Second
		} else if at, parseErr := http.ParseTime(status.RetryAfter); parseErr == nil {
			delay = max(0, time.Until(at))
		}
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= delay {
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(delay):
		}
	}
	if err != nil {
		return "", err
	}
	return result.text()
}
