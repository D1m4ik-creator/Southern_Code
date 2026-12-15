// Package gigachat provides non-streaming text completions through GigaChat REST v1.
package gigachat

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/llm"
)

const (
	defaultOAuthURL = "https://ngw.devices.sberbank.ru:9443/api/v2/oauth"
	defaultBaseURL  = "https://api.giga.chat/v1"
	requestTimeout  = 90 * time.Second
	maxResponseSize = 4 << 20
)

// Config contains credentials and optional endpoint, model, and trust overrides.
// BaseURL is the API prefix, for example https://api.giga.chat/v1.
// CAFile is a PEM bundle added to system roots. HTTP is allowed only on loopback.
type Config struct {
	Credentials string
	Scope       string
	Model       string
	OAuthURL    string
	BaseURL     string
	CAFile      string
}

type Message = llm.Message
type HTTPError = llm.HTTPError

// Client is safe for concurrent calls. It caches and refreshes the OAuth token.
type Client struct {
	credentials, scope, model, oauthURL, baseURL, completionURL string
	http                                                        *http.Client
	mu                                                          sync.Mutex
	token                                                       string
	refreshAt                                                   time.Time
	refreshing                                                  chan struct{}
}

func New(cfg Config) (*Client, error) {
	credentials := strings.TrimSpace(cfg.Credentials)
	if len(credentials) >= 6 && strings.EqualFold(credentials[:6], "Basic ") {
		credentials = strings.TrimSpace(credentials[6:])
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(credentials)
	if err != nil || len(decoded) == 0 || strings.ContainsAny(credentials, "\r\n") {
		return nil, errors.New("gigachat: credentials must be a Base64 authorization key")
	}
	if cfg.Scope == "" {
		cfg.Scope = "GIGACHAT_API_PERS"
	}
	if cfg.Model == "" {
		cfg.Model = "GigaChat"
	}
	if cfg.OAuthURL == "" {
		cfg.OAuthURL = defaultOAuthURL
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	if !validEndpoint(cfg.OAuthURL) || !validEndpoint(cfg.BaseURL) {
		return nil, errors.New("gigachat: endpoints require HTTPS without user info, query or fragment (HTTP loopback is allowed)")
	}
	var roots *x509.CertPool
	if cfg.CAFile != "" {
		roots, err = x509.SystemCertPool()
		if err != nil {
			return nil, errors.New("gigachat: cannot load system CA certificates")
		}
		pem, readErr := os.ReadFile(cfg.CAFile)
		if readErr != nil || !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("gigachat: cannot load CA bundle")
		}
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          20,
		MaxIdleConnsPerHost:   10,
		ForceAttemptHTTP2:     true,
	}
	return &Client{
		credentials: credentials, scope: cfg.Scope, model: cfg.Model,
		oauthURL: cfg.OAuthURL, baseURL: strings.TrimRight(cfg.BaseURL, "/"), completionURL: strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions",
		http: &http.Client{Transport: transport, Timeout: requestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func validEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "http" && ip != nil && ip.IsLoopback()
}

// Complete returns a full assistant reply. Truncated, filtered and function-call
// replies are errors. A 401 refreshes the token and retries exactly once.
// The overall call has a 90-second limit; a shorter caller deadline takes priority.
func (c *Client) Complete(ctx context.Context, messages []Message) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if err := validateMessages(messages); err != nil {
		return "", err
	}
	wire := make([]apiMessage, len(messages))
	for i, message := range messages {
		wire[i] = apiMessage{Message: message}
	}
	return c.complete(ctx, wire, "")
}

func validateMessages(messages []Message) error {
	if len(messages) == 0 {
		return errors.New("gigachat: messages are required")
	}
	for _, message := range messages {
		if message.Role != "system" && message.Role != "user" && message.Role != "assistant" {
			return errors.New("gigachat: unsupported message role")
		}
	}
	return nil
}

type apiMessage struct {
	Message
	Attachments []string `json:"attachments,omitempty"`
}

func (c *Client) complete(ctx context.Context, messages []apiMessage, functionCall string) (string, error) {
	payload, err := json.Marshal(struct {
		Model        string       `json:"model"`
		Messages     []apiMessage `json:"messages"`
		Stream       bool         `json:"stream"`
		FunctionCall string       `json:"function_call,omitempty"`
	}{c.model, messages, false, functionCall})
	if err != nil {
		return "", errors.New("gigachat: cannot encode messages")
	}
	var result completion
	if err := c.authorizedRequest(ctx, "completion", c.completionURL, "application/json", payload, &result); err != nil {
		return "", err
	}
	return result.text()
}

type completion struct {
	Choices []struct {
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
}

func (result completion) text() (string, error) {
	if len(result.Choices) != 1 {
		return "", errors.New("gigachat completion: expected one choice")
	}
	choice := result.Choices[0]
	if choice.FinishReason != "stop" {
		return "", errors.New("gigachat completion: reply is incomplete or unavailable")
	}
	if choice.Message.Role != "assistant" || strings.TrimSpace(choice.Message.Content) == "" {
		return "", errors.New("gigachat completion: missing assistant text")
	}
	return choice.Message.Content, nil
}

func (c *Client) authorizedRequest(ctx context.Context, operation, endpoint, contentType string, body []byte, result any) error {
	token, err := c.accessToken(ctx, "")
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 2; attempt++ {
		err = c.request(ctx, operation, endpoint, "Bearer "+token, contentType, body, result)
		var httpErr *HTTPError
		if attempt == 0 && errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusUnauthorized {
			token, err = c.accessToken(ctx, token)
			if err != nil {
				return err
			}
			continue
		}
		return err
	}
	return errors.New("gigachat: retry exhausted")
}

func (c *Client) accessToken(ctx context.Context, rejected string) (string, error) {
	for {
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("gigachat oauth: %w", err)
		}
		c.mu.Lock()
		if c.token != "" && c.token != rejected && time.Now().Before(c.refreshAt) {
			token := c.token
			c.mu.Unlock()
			return token, nil
		}
		if pending := c.refreshing; pending != nil {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return "", fmt.Errorf("gigachat oauth: %w", ctx.Err())
			case <-pending:
				continue
			}
		}
		pending := make(chan struct{})
		c.refreshing = pending
		c.mu.Unlock()
		token, refreshAt, err := c.fetchToken(ctx)
		c.mu.Lock()
		if err == nil {
			c.token, c.refreshAt = token, refreshAt
		}
		c.refreshing = nil
		close(pending)
		c.mu.Unlock()
		return token, err
	}
}

func (c *Client) fetchToken(ctx context.Context) (string, time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var result struct {
		AccessToken string `json:"access_token"`
		ExpiresAt   int64  `json:"expires_at"`
	}
	body := []byte(url.Values{"scope": {c.scope}}.Encode())
	if err := c.request(ctx, "oauth", c.oauthURL, "Basic "+c.credentials, "application/x-www-form-urlencoded", body, &result); err != nil {
		return "", time.Time{}, err
	}
	// Official examples contain both Unix milliseconds and Unix seconds.
	expires := time.UnixMilli(result.ExpiresAt)
	if result.ExpiresAt < 1_000_000_000_000 {
		expires = time.Unix(result.ExpiresAt, 0)
	}
	ttl := time.Until(expires)
	if strings.TrimSpace(result.AccessToken) == "" || strings.ContainsAny(result.AccessToken, " \t\r\n") || ttl <= 0 {
		return "", time.Time{}, errors.New("gigachat oauth: invalid token or expiry")
	}
	margin := 30 * time.Second
	if ttl < 60*time.Second {
		margin = ttl / 10
	}
	return result.AccessToken, expires.Add(-margin), nil
}

func (c *Client) request(ctx context.Context, operation, endpoint, auth, contentType string, body []byte, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("gigachat: cannot create request")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return errors.New("gigachat: cannot generate request identifier")
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	req.Header.Set("RqUID", fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]))
	req.Header.Set("Authorization", auth)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", contentType)
	response, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("gigachat %s: %w", operation, ctx.Err())
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("gigachat %s: %w", operation, context.DeadlineExceeded)
		}
		return fmt.Errorf("gigachat %s: transport failed", operation)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return &HTTPError{Operation: operation, StatusCode: response.StatusCode, RetryAfter: response.Header.Get("Retry-After")}
	}
	// The file-delete endpoint guarantees HTTP 200 without a response schema.
	if result == nil {
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return fmt.Errorf("gigachat %s: expected JSON response", operation)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("gigachat %s: %w", operation, ctx.Err())
		}
		return fmt.Errorf("gigachat %s: response read failed", operation)
	}
	if len(data) > maxResponseSize {
		return fmt.Errorf("gigachat %s: response too large", operation)
	}
	if json.Unmarshal(data, result) != nil {
		return fmt.Errorf("gigachat %s: invalid JSON response", operation)
	}
	return nil
}
