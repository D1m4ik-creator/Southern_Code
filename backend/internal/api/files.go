package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/llm"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
)

const maxFileSize = 8 << 20

var resourceNames = []string{
	"assignment.txt", "assignment.docx", "equipment.pdf", "inventory.xlsx", "capabilities.doc", "handbook.djvu",
	"shaft-1.pdf", "shaft-1-requirements.png", "shaft-2.pdf", "shaft-2-requirements.png", "shaft-2-variants.png",
	"housing-1.pdf", "housing-1-requirements.png", "housing-2.pdf", "housing-2-requirements.png",
}

func (srv *server) available(name string) bool {
	if srv.DataDir == "" || !slices.Contains(resourceNames, name) {
		return false
	}
	info, err := os.Lstat(filepath.Join(srv.DataDir, name))
	return err == nil && info.Mode().IsRegular()
}

func (srv *server) library(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	files := []string{}
	for _, name := range resourceNames {
		if srv.available(name) {
			files = append(files, name)
		}
	}
	respond(w, 200, map[string]any{"department": mentor.PlantDepartment, "parts": mentor.Parts(),
		"files": files, "catalog": srv.Assistant.Catalog.Stats(), "assistant": srv.Assistant.Mode()})
	return nil
}

func (srv *server) resource(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	name := r.PathValue("name")
	if !srv.available(name) {
		return mentor.ErrNotFound
	}
	f, err := os.Open(filepath.Join(srv.DataDir, name))
	if err != nil {
		return mentor.ErrNotFound
	}
	defer f.Close()
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	http.ServeContent(w, r, name, time.Time{}, f)
	return nil
}

func (srv *server) search(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	kind, q := r.PathValue("kind"), strings.TrimSpace(r.URL.Query().Get("q"))
	if !slices.Contains([]string{"tools", "equipment", "handbook", "capabilities"}, kind) {
		return mentor.ErrNotFound
	}
	if q == "" || !mentor.ValidText(q, 140) || len(strings.Fields(q)) > 32 {
		return mentor.Invalid("укажите запрос q до 140 символов и 32 слов")
	}
	limit, err := number(r, "limit", 10, 50)
	if err != nil {
		return err
	}
	hits := srv.Assistant.Catalog.Search(kind, q, int(limit))
	respond(w, 200, hits)
	return nil
}

func (srv *server) upload(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	t, err := srv.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return err
	}
	archived, err := srv.Store.DocumentHistory(r.Context(), u.Login, t.ID)
	if err != nil {
		return err
	}
	if t.CompletedAt != nil || len(archived) >= 48 {
		return mentor.ErrState
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFileSize+128*1024)
	if err := r.ParseMultipartForm(maxFileSize + 128*1024); err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			return errSize
		}
		return mentor.Invalid("нужен multipart/form-data с одним файлом")
	}
	defer r.MultipartForm.RemoveAll()
	if len(r.MultipartForm.File) != 1 || len(r.MultipartForm.File["file"]) != 1 {
		return mentor.Invalid("прикрепите ровно один файл в поле file")
	}
	version, err := strconv.ParseInt(r.PostForm.Get("version"), 10, 64)
	if err != nil {
		return mentor.Invalid("укажите version")
	}
	if err := workflow.CheckVersion(t, version); err != nil {
		return err
	}
	stageID := r.PostForm.Get("stage_id")
	supersedes := r.PostForm.Get("supersedes")
	current := t.Current()
	if current == nil || (!current.Editable() && !(u.Role == mentor.Mentor && supersedes != "" && current.Status == mentor.InReview)) {
		return mentor.ErrState
	}
	if (u.Role == mentor.Trainee && stageID != current.ID) || (u.Role == mentor.Mentor && stageID != "") {
		return mentor.ErrForbidden
	}
	if u.Role == mentor.Mentor && t.Stages[0].Latest() != nil && supersedes == "" {
		return mentor.Invalid("общие материалы фиксируются при первой отправке")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return mentor.Invalid("не удалось прочитать файл")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil || len(data) > maxFileSize {
		return errSize
	}
	doc, err := document(header.Filename, r.PostForm.Get("excerpt"), data)
	if err != nil {
		return err
	}
	doc.Author = u.Login
	doc.StageID = stageID
	doc.CreatedAt = now()
	if err := prepareRevision(t, &doc, r.PostForm.Get("revision"), supersedes, u); err != nil {
		return err
	}
	if u.Role == mentor.Mentor && !strings.HasPrefix(doc.ContentType, "text/") {
		bytes, count := doc.Size, 1
		for _, existing := range t.Documents {
			if existing.ID == supersedes || slices.ContainsFunc(t.Documents, func(d mentor.Document) bool { return d.Supersedes == existing.ID }) {
				continue
			}
			if existing.StageID == "" && !strings.HasPrefix(existing.ContentType, "text/") {
				bytes += existing.Size
				count++
			}
		}
		if count > 4 || bytes > 12<<20 {
			return mentor.Invalid("в задании помещается до 4 общих изображений или PDF общим размером до 12 МиБ")
		}
	}
	t.Documents = append(t.Documents, doc)
	if u.Role == mentor.Mentor {
		current.Check = nil
	}
	return srv.save(w, r, u, t, data)
}

func document(name, excerpt string, data []byte) (mentor.Document, error) {
	if len(data) == 0 || name == "" || len(name) > 220 || strings.ContainsAny(name, "/\\:\x00\n\r") || !utf8.ValidString(name) || !mentor.ValidText(excerpt, 3000) {
		return mentor.Document{}, mentor.Invalid("проверьте имя, содержимое и описание файла")
	}
	detected := http.DetectContentType(data)
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case (ext == ".txt" || ext == ".md") && utf8.Valid(data) && !bytes.ContainsRune(data, 0):
		detected = "text/plain; charset=utf-8"
		if !mentor.ValidText(string(data), 3000) {
			return mentor.Document{}, mentor.Invalid("текстовое вложение должно содержать до 3000 символов, чтобы ИИ получил его целиком")
		}
		excerpt = string(data)
	case ext == ".pdf" && detected == "application/pdf":
		if !bytes.Contains(data[max(0, len(data)-2048):], []byte("%%EOF")) {
			return mentor.Document{}, mentor.Invalid("повреждённый PDF")
		}
	case ext == ".png" && detected == "image/png", (ext == ".jpeg" || ext == ".jpg") && detected == "image/jpeg":
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 50_000_000 {
			return mentor.Document{}, mentor.Invalid("повреждённое или слишком большое изображение")
		}
	default:
		return mentor.Document{}, mentor.Invalid("поддерживаются PNG, JPEG, PDF и текст UTF-8 в TXT или MD")
	}
	hash := sha256.Sum256(data)
	return mentor.Document{ID: mentor.ID(), Name: name, ContentType: detected, Size: len(data), SHA256: hex.EncodeToString(hash[:]), Excerpt: excerpt}, nil
}

func (srv *server) download(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	t, err := srv.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return err
	}
	id := r.PathValue("file")
	archived, err := srv.Store.DocumentHistory(r.Context(), u.Login, t.ID)
	if err != nil {
		return err
	}
	for _, d := range archived {
		if d.ID != id {
			continue
		}
		data, err := srv.Store.Content(r.Context(), t.ID, id)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": d.Name}))
		w.Header().Set("Content-Type", d.ContentType)
		http.ServeContent(w, r, d.Name, d.CreatedAt, bytes.NewReader(data))
		return nil
	}
	return mentor.ErrNotFound
}

// Scope binary context to the requested document or the selected revision and its brief.
// Text-only excerpts are already part of the structured context.
func (srv *server) evidence(ctx context.Context, t *mentor.Task, ids []string, includeBrief bool) ([]llm.File, error) {
	if srv.Assistant.Model == nil {
		return nil, nil
	}
	var files []llm.File
	total := 0
	for _, d := range t.Documents {
		// Explicit attachment IDs keep the exact historical revision. Brief context uses latest only.
		if !slices.Contains(ids, d.ID) && slices.ContainsFunc(t.Documents, func(other mentor.Document) bool { return other.Supersedes == d.ID }) {
			continue
		}
		if !slices.Contains(ids, d.ID) && !(includeBrief && d.StageID == "") {
			continue
		}
		if strings.HasPrefix(d.ContentType, "text/") {
			continue
		}
		total += d.Size
		if total > 24<<20 || len(files) >= 8 {
			return nil, mentor.Invalid("для GigaChat оставьте до 8 вложений общим объёмом до 24 МиБ")
		}
		data, err := srv.Store.Content(ctx, t.ID, d.ID)
		if err != nil {
			return nil, err
		}
		files = append(files, llm.File{Name: d.Name, ContentType: d.ContentType, Data: data})
	}
	return files, nil
}
