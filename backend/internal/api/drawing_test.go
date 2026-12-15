package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func TestUploadRevisionKeepsOriginalBytes(t *testing.T) {
	w := setup(t)
	task := w.assign("shaft-1")
	var first string
	for i, revision := range []string{"A", "B"} {
		var payload bytes.Buffer
		form := multipart.NewWriter(&payload)
		_ = form.WriteField("version", strconv.FormatInt(task.Version, 10))
		_ = form.WriteField("revision", revision)
		if i > 0 {
			_ = form.WriteField("supersedes", first)
		}
		file, err := form.CreateFormFile("file", "drawing.txt")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = file.Write([]byte(revision))
		_ = form.Close()
		req := httptest.NewRequest("POST", apiPrefix+"/tasks/"+task.ID+"/files", &payload)
		req.Header.Set("Content-Type", form.FormDataContentType())
		webCredentials(req, w.mentorToken)
		rec := httptest.NewRecorder()
		w.handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body.String())
		}
		if err = json.Unmarshal(rec.Body.Bytes(), &task); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = task.Documents[0].ID
		}
	}
	old, err := w.db.Content(t.Context(), task.ID, first)
	if err != nil || string(old) != "A" {
		t.Fatal("old bytes changed", err, string(old))
	}
	if task.Documents[1].Supersedes != first || task.Documents[1].RootID != first {
		t.Fatal(task.Documents)
	}
	var view struct{ Items []mentor.Document }
	w.request("GET", apiPrefix+"/tasks/"+task.ID+"/files/"+first+"/revisions", w.traineeToken, nil, 200, &view)
	if len(view.Items) != 2 || view.Items[1].Revision != "B" {
		t.Fatal(view)
	}
}

func TestDocumentRevisionPreservesLineage(t *testing.T) {
	old := mentor.Document{ID: "first", Revision: "A", Author: "mentor"}
	task := mentor.Task{Documents: []mentor.Document{old}}
	user := mentor.User{Login: "mentor", Role: mentor.Mentor}
	next := mentor.Document{ID: "second", Author: "mentor"}
	if err := prepareRevision(&task, &next, "B", "first", user); err != nil {
		t.Fatal(err)
	}
	if next.RootID != "first" || next.Supersedes != "first" || next.Revision != "B" {
		t.Fatal(next)
	}
	task.Documents = append(task.Documents, next)
	if err := prepareRevision(&task, &mentor.Document{ID: "third"}, "C", "first", user); err != mentor.ErrState {
		t.Fatal(err)
	}
	if err := prepareRevision(&task, &mentor.Document{ID: "third"}, "A", "second", user); err == nil {
		t.Fatal("duplicate revision")
	}
	if err := prepareRevision(&task, &mentor.Document{ID: "third"}, "C", "second", mentor.User{Login: "other"}); err != mentor.ErrForbidden {
		t.Fatal(err)
	}
	if task.Documents[0].Revision != "A" {
		t.Fatal("historical document changed")
	}
}

func TestVerifiedShaftCoordinatesAndHash(t *testing.T) {
	for _, query := range []string{"180%", "п. 20", "2026"} {
		if len(curatedLocations(shaftRequirementsSHA, query, 1)) != 0 {
			t.Fatal("unrelated number", query)
		}
	}
	for _, q := range []string{"контакт", "contact", "кромки", "угол", "material"} {
		got := curatedLocations(shaftRequirementsSHA, q, 1)
		if len(got) != 1 || got[0].Method != "verified_sha256" || got[0].Rect[0]+got[0].Rect[2] > 1 || got[0].Rect[1]+got[0].Rect[3] > 1 {
			t.Fatal(q, got)
		}
	}
	if len(curatedLocations("different", "контакт", 1)) != 0 || len(curatedLocations(shaftRequirementsSHA, "контакт", 2)) != 0 {
		t.Fatal("wrong file/page")
	}
}

func TestOCRNormalizedCoordinatesAndMiss(t *testing.T) {
	tsv := []byte("level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n1\t1\t0\t0\t0\t0\t0\t0\t1000\t2000\t-1\t\n5\t1\t1\t1\t1\t1\t100\t200\t200\t30\t95\tКонтакт\n5\t1\t1\t1\t1\t2\t310\t200\t80\t30\t90\t80%\n")
	got := parseOCR(tsv, "контакт 80%", 3)
	if len(got) != 1 || got[0].Page != 3 || got[0].Rect[0] != .1 || got[0].Rect[1] != .1 || got[0].Rect[2] != .29 {
		t.Fatal(got)
	}
	if len(parseOCR(tsv, "Азотирование", 1)) != 0 {
		t.Fatal("false match")
	}
}

func TestRevisionAndLocateREST(t *testing.T) {
	w := setup(t)
	task := w.assign("shaft-1")
	doc := mentor.Document{ID: mentor.ID(), SHA256: shaftRequirementsSHA, ContentType: "image/png", Author: "mentor", CreatedAt: time.Now(), Revision: "A"}
	task.Documents = append(task.Documents, doc)
	if err := w.db.Save(context.Background(), &task, nil); err != nil {
		t.Fatal(err)
	}
	base := apiPrefix + "/tasks/" + task.ID + "/files/" + doc.ID
	key := w.personalKey(w.mentorToken, false, 201)
	var result drawingLocation
	raw := w.callAs(key, "locate_drawing", map[string]any{"task_id": task.ID, "file_id": doc.ID, "page": 1, "query": "контакт"}, true)
	if err := json.Unmarshal([]byte(raw), &result); err != nil || len(result.Matches) != 1 || result.Matches[0].Point != "5" {
		t.Fatal("MCP locator", err, result)
	}
	var loc drawingLocation
	w.request("POST", base+"/locate", w.traineeToken, map[string]any{"query": "контакт", "page": 1}, 200, &loc)
	if loc.Status != "matched" || len(loc.Matches) != 1 {
		t.Fatal(loc)
	}
	w.request("POST", base+"/locate", w.mentorToken, map[string]any{"query": "", "page": 1}, 422, nil)
	var revisions struct{ Items []mentor.Document }
	w.request("GET", base+"/revisions", w.mentorToken, nil, 200, &revisions)
	if len(revisions.Items) != 1 || revisions.Items[0].Revision != "A" {
		t.Fatal(revisions)
	}
}
