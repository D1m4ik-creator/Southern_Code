package gigachat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/llm"
)

const cloudEndpoint = "https://foundation-models.api.cloud.ru/v1/chat/completions"
const cloudGigaChat = "GigaChat/GigaChat-4-708B-A41"

// Cloud uses the Foundation Models protocol with one fixed model and no
// fallback. Only text input is enabled for this integration.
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

func (*Cloud) SupportsBinary() bool { return false }

func (c *Cloud) CompleteWithFiles(ctx context.Context, messages []Message, files []File) (string, error) {
	if err := validateMessages(messages); err != nil {
		return "", err
	}
	if len(files) > 0 {
		return "", llm.ErrUnsupportedEvidence
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	payload, err := json.Marshal(struct {
		Model       string    `json:"model"`
		Messages    []Message `json:"messages"`
		MaxTokens   int       `json:"max_tokens"`
		Temperature float64   `json:"temperature"`
	}{cloudGigaChat, messages, 3000, 0.2})
	if err != nil {
		return "", errors.New("cloud.ru: cannot encode messages")
	}
	var result completion
	err = c.client.request(ctx, "cloud_completion", c.endpoint, "Bearer "+c.key, "application/json", payload, &result)
	if err != nil {
		return "", err
	}
	return result.text()
}
