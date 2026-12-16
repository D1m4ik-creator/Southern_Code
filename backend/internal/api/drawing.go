package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func (s *server) drawingRoutes(register func(string, string, endpoint)) {
	register("GET", "/tasks/{task}/files/{file}/revisions", s.documentRevisions)
	register("POST", "/tasks/{task}/files/{file}/locate", s.locateDocument)
}

func prepareRevision(t *mentor.Task, d *mentor.Document, revision, supersedes string, u mentor.User) error {
	revision = strings.TrimSpace(revision)
	if !mentor.ValidText(revision, 100) {
		return mentor.Invalid("редакция до 100 символов")
	}
	d.Revision = revision
	d.RootID = d.ID
	if supersedes == "" {
		return nil
	}
	if revision == "" {
		return mentor.Invalid("укажите revision новой редакции")
	}
	old, ok := documentByID(t, supersedes)
	if !ok {
		return mentor.ErrNotFound
	}
	if old.Author != u.Login || old.StageID != d.StageID {
		return mentor.ErrForbidden
	}
	if slices.ContainsFunc(t.Documents, func(v mentor.Document) bool { return v.Supersedes == old.ID }) {
		return mentor.ErrState
	}
	root := old.RootID
	if root == "" {
		root = old.ID
	}
	if slices.ContainsFunc(t.Documents, func(v mentor.Document) bool { return (v.RootID == root || v.ID == root) && v.Revision == revision }) {
		return mentor.Invalid("такая редакция уже существует")
	}
	d.RootID = root
	d.Supersedes = old.ID
	return nil
}

func documentByID(t *mentor.Task, id string) (mentor.Document, bool) {
	for _, d := range t.Documents {
		if d.ID == id {
			return d, true
		}
	}
	return mentor.Document{}, false
}

func (s *server) documentRevisions(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	t, err := s.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return err
	}
	archived, err := s.Store.DocumentHistory(r.Context(), u.Login, t.ID)
	if err != nil {
		return err
	}
	historyTask := *t
	historyTask.Documents = archived
	d, ok := documentByID(&historyTask, r.PathValue("file"))
	if !ok {
		return mentor.ErrNotFound
	}
	root := d.RootID
	if root == "" {
		root = d.ID
	}
	items := []mentor.Document{}
	for _, v := range archived {
		if v.ID == root || v.RootID == root {
			items = append(items, v)
		}
	}
	respond(w, 200, map[string]any{"root_id": root, "items": items})
	return nil
}

type drawingMatch struct {
	Method     string    `json:"method"`
	Page       int       `json:"page"`
	Point      string    `json:"point,omitempty"`
	Quote      string    `json:"quote"`
	Rect       []float64 `json:"rect"`
	Confidence float64   `json:"confidence"`
}

type drawingLocation struct {
	Status  string         `json:"status"`
	SHA256  string         `json:"sha256"`
	Matches []drawingMatch `json:"matches"`
	Notice  string         `json:"notice,omitempty"`
}

func (s *server) locateDocument(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	t, err := s.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return err
	}
	var in struct {
		Query string `json:"query"`
		Page  int    `json:"page"`
	}
	if err = decode(r, &in); err != nil {
		return err
	}
	result, err := s.locateFile(r.Context(), t, r.PathValue("file"), in.Query, in.Page)
	if err != nil {
		return err
	}
	respond(w, 200, result)
	return nil
}

func (s *server) locateFile(ctx context.Context, t *mentor.Task, fileID, query string, page int) (drawingLocation, error) {
	d, ok := documentByID(t, fileID)
	if !ok {
		return drawingLocation{}, mentor.ErrNotFound
	}
	if strings.TrimSpace(query) == "" || !mentor.ValidText(query, 200) || page < 1 || page > 10000 {
		return drawingLocation{}, mentor.Invalid("нужны query до 200 символов и page от 1 до 10000")
	}
	if !strings.HasPrefix(d.ContentType, "image/") && d.ContentType != "application/pdf" {
		return drawingLocation{}, mentor.Invalid("локатор поддерживает изображения и PDF")
	}
	result := drawingLocation{SHA256: d.SHA256, Matches: curatedLocations(d.SHA256, query, page)}
	if len(result.Matches) > 0 {
		result.Status = "matched"
		return result, nil
	}
	data, err := s.Store.Content(ctx, t.ID, d.ID)
	if err != nil {
		return drawingLocation{}, err
	}
	select {
	case drawingSlots <- struct{}{}:
		defer func() { <-drawingSlots }()
	default:
		return drawingLocation{}, errLimit
	}
	return locateDrawing(ctx, data, d, query, page), nil
}

// locateDrawing never transmits document bytes to an external service.
func locateDrawing(ctx context.Context, data []byte, d mentor.Document, query string, page int) drawingLocation {
	out := drawingLocation{SHA256: d.SHA256, Matches: curatedLocations(d.SHA256, query, page)}
	if len(out.Matches) > 0 {
		out.Status = "matched"
		return out
	}
	out.Matches, out.Notice = ocrLocations(ctx, data, d.ContentType, query, page)
	if len(out.Matches) > 0 {
		out.Status = "matched"
	} else if out.Notice != "" {
		out.Status = "unavailable"
	} else {
		out.Status = "not_found"
	}
	return out
}

var drawingSlots = make(chan struct{}, 1)
