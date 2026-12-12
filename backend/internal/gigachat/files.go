package gigachat

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/llm"
)

const (
	maxFiles       = 8
	maxFileSize    = 8 << 20
	maxFilesSize   = 24 << 20
	cleanupTimeout = 10 * time.Second
)

// File is a PNG, JPEG or PDF attachment. ContentType may be empty to infer it.
// Name must be a plain filename. Data is never written to disk by this package.
type File = llm.File

// CleanupError means temporary provider files could not all be deleted.
// Failed is a count; file identifiers and contents are deliberately omitted.
type CleanupError struct {
	Failed int
	Cause  error
}

func (e *CleanupError) Error() string {
	return fmt.Sprintf("gigachat cleanup: failed to delete %d temporary file(s)", e.Failed)
}

func (e *CleanupError) Unwrap() error { return e.Cause }

// CompleteWithFiles uploads up to 8 temporary attachments (8 MiB each, 24 MiB
// total), obtains a reply, then deletes the files. Each file has its own user
// message, so no message contains more than one image. PDF enables automatic
// document reading. Cleanup has an independent 10-second limit and its failure
// returns an error even if generation succeeded. Unknown IDs after a lost or
// malformed upload response cannot safely be deleted by this client.
func (c *Client) CompleteWithFiles(ctx context.Context, messages []Message, files []File) (text string, err error) {
	if len(files) == 0 {
		return c.Complete(ctx, messages)
	}
	if err := validateMessages(messages); err != nil {
		return "", err
	}
	types, err := validateFiles(files)
	if err != nil {
		return "", err
	}
	lastUser := -1
	wire := make([]apiMessage, len(messages), len(messages)+len(files)-1)
	for i, message := range messages {
		wire[i] = apiMessage{Message: message}
		if message.Role == "user" {
			lastUser = i
		}
	}
	if lastUser == -1 {
		return "", errors.New("gigachat: attachments require a user message")
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	ids := make([]string, 0, len(files))
	defer func() {
		cleanupCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer stop()
		if cleanupErr := c.deleteFiles(cleanupCtx, ids); cleanupErr != nil {
			text, err = "", errors.Join(err, cleanupErr)
		}
	}()
	functionCall := ""
	for i, file := range files {
		id, uploadErr := c.uploadFile(ctx, file, types[i])
		if uploadErr != nil {
			return "", uploadErr
		}
		ids = append(ids, id)
		if types[i] == "application/pdf" {
			functionCall = "auto"
		}
		if i == 0 {
			wire[lastUser].Attachments = []string{id}
		} else {
			wire = append(wire, apiMessage{Message: Message{Role: "user", Content: "Дополнительный материал для текущего задания."}, Attachments: []string{id}})
		}
	}
	return c.complete(ctx, wire, functionCall)
}

func validateFiles(files []File) ([]string, error) {
	if len(files) > maxFiles {
		return nil, errors.New("gigachat: at most 8 attachments are allowed")
	}
	types := make([]string, len(files))
	total := 0
	for i, file := range files {
		if strings.TrimSpace(file.Name) == "" || len(file.Name) > 255 || strings.ContainsAny(file.Name, "/\\:\x00\r\n") || file.Name == "." || file.Name == ".." {
			return nil, errors.New("gigachat: attachment name must be a plain filename")
		}
		if len(file.Data) == 0 || len(file.Data) > maxFileSize {
			return nil, errors.New("gigachat: attachment must contain 1 byte to 8 MiB")
		}
		total += len(file.Data)
		if total > maxFilesSize {
			return nil, errors.New("gigachat: attachments exceed 24 MiB in total")
		}
		detected := http.DetectContentType(file.Data)
		if detected != "image/png" && detected != "image/jpeg" && detected != "application/pdf" {
			return nil, errors.New("gigachat: attachments must be PNG, JPEG or PDF")
		}
		if file.ContentType != "" {
			provided, _, err := mime.ParseMediaType(file.ContentType)
			if err != nil || provided != detected {
				return nil, errors.New("gigachat: attachment content type does not match its data")
			}
		}
		types[i] = detected
	}
	return types, nil
}

func (c *Client) uploadFile(ctx context.Context, file File, contentType string) (string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("purpose", "general"); err != nil {
		return "", errors.New("gigachat upload: cannot encode attachment")
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": file.Name}))
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return "", errors.New("gigachat upload: cannot encode attachment")
	}
	if _, err := part.Write(file.Data); err != nil {
		return "", errors.New("gigachat upload: cannot encode attachment")
	}
	if err := writer.Close(); err != nil {
		return "", errors.New("gigachat upload: cannot encode attachment")
	}
	var result struct {
		ID string `json:"id"`
	}
	if err := c.authorizedRequest(ctx, "upload", c.baseURL+"/files", writer.FormDataContentType(), body.Bytes(), &result); err != nil {
		return "", err
	}
	if !validFileID(result.ID) {
		return "", errors.New("gigachat upload: invalid file identifier; remote deletion cannot be confirmed")
	}
	return result.ID, nil
}

func validFileID(id string) bool {
	if len(id) == 0 || len(id) > 128 {
		return false
	}
	for _, ch := range id {
		if ch != '-' && ch != '_' && (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') && (ch < '0' || ch > '9') {
			return false
		}
	}
	return true
}

func (c *Client) deleteFiles(ctx context.Context, ids []string) error {
	var failures []error
	for _, id := range ids {
		if err := c.authorizedRequest(ctx, "delete", c.baseURL+"/files/"+id+"/delete", "application/json", nil, nil); err != nil {
			failures = append(failures, err)
		}
	}
	if len(failures) != 0 {
		return &CleanupError{Failed: len(failures), Cause: errors.Join(failures...)}
	}
	return nil
}
