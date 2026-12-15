// Package llm defines the application boundary for model providers.
package llm

import (
	"context"
	"errors"
	"fmt"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type File struct {
	Name        string
	ContentType string
	Data        []byte
}

type Model interface {
	CompleteWithFiles(context.Context, []Message, []File) (string, error)
}

type HTTPError struct {
	RetryAfter string
	Operation  string
	StatusCode int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("model %s: HTTP %d", e.Operation, e.StatusCode)
}

var ErrUnsupportedEvidence = errors.New("текущая модель не поддерживает этот формат вложения")
