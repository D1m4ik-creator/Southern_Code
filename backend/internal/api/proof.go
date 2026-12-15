package api

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func (srv *server) proofRoutes(register func(string, string, endpoint)) {
	const stage = "/tasks/{task}/stages/{stage}"
	register("GET", stage+"/comparison", srv.compareSubmissions)
	const sub = stage + "/submissions/{submission}"
	register("GET", sub+"/evidence", srv.findingEvidence)
	register("PUT", sub+"/evidence", srv.attestEvidence)
	register("GET", sub+"/finding-reviews", srv.findingReviews)
	register("PUT", sub+"/finding-reviews", srv.assessFindings)
	register("POST", sub+"/missed-findings", srv.addMissedFinding)
}

func (srv *server) compareSubmissions(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	_, stage, err := srv.stage(r, u)
	if err != nil {
		return err
	}
	toID, fromID := r.URL.Query().Get("to"), r.URL.Query().Get("from")
	to := stage.Latest()
	if toID != "" {
		to, err = stage.Submission(toID)
		if err != nil {
			return err
		}
	}
	if to == nil {
		return mentor.ErrNotFound
	}
	var from *mentor.Submission
	if fromID != "" {
		from, err = stage.Submission(fromID)
		if err != nil {
			return err
		}
	} else {
		for i := range stage.Submissions {
			if stage.Submissions[i].ID == to.ID && i > 0 {
				from = &stage.Submissions[i-1]
				break
			}
		}
	}
	if from != nil && slices.IndexFunc(stage.Submissions, func(s mentor.Submission) bool { return s.ID == from.ID }) >= slices.IndexFunc(stage.Submissions, func(s mentor.Submission) bool { return s.ID == to.ID }) {
		return mentor.Invalid("from должен предшествовать to")
	}
	respond(w, 200, mentor.CompareSubmissions(stage, from, to))
	return nil
}

type evidenceRow struct {
	Finding        mentor.Finding          `json:"finding"`
	SubmittedValue string                  `json:"submitted_value"`
	Source         *mentor.Source          `json:"source,omitempty"`
	SourceURL      string                  `json:"source_url,omitempty"`
	LocatorStatus  string                  `json:"locator_status"`
	Attestation    *mentor.FindingEvidence `json:"attestation,omitempty"`
	Document       *mentor.Document        `json:"document,omitempty"`
	Automatic      []drawingMatch          `json:"automatic,omitempty"`
}

func (srv *server) findingEvidence(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	task, stage, err := srv.stage(r, u)
	if err != nil {
		return err
	}
	sub, err := stage.Submission(r.PathValue("submission"))
	if err != nil {
		return err
	}
	respond(w, 200, map[string]any{"submission_id": sub.ID, "items": srv.evidenceRows(task, sub)})
	return nil
}

func (srv *server) evidenceRows(task *mentor.Task, sub *mentor.Submission) []evidenceRow {
	rows := []evidenceRow{}
	sources := append(slices.Clone(sub.Check.Sources), task.Part.Sources...)
	for _, f := range sub.Check.Findings {
		row := evidenceRow{Finding: f, SubmittedValue: sub.Work.Fields[f.Field], LocatorStatus: "unresolved"}
		for _, source := range sources {
			if source.ID == f.Source {
				copy := source
				row.Source = &copy
				row.LocatorStatus = "curated_reference"
				if srv.available(source.File) {
					row.SourceURL = "/api/v1/library/" + url.PathEscape(source.File)
					if data, err := os.ReadFile(filepath.Join(srv.DataDir, source.File)); err == nil {
						hash := sha256.Sum256(data)
						row.Automatic = automaticFindingLocation(hex.EncodeToString(hash[:]), f)
					}
				}
				break
			}
		}
		documentID := f.Source
		for _, e := range task.ProofFor(sub.ID).Evidence {
			if e.FindingID == f.ID {
				copy := e
				row.Attestation = &copy
				row.LocatorStatus = "mentor_attested"
				documentID = e.DocumentID
				break
			}
		}
		for i := range task.Documents {
			if task.Documents[i].ID == documentID {
				row.Document = &task.Documents[i]
				row.SourceURL = "/api/v1/tasks/" + task.ID + "/files/" + documentID
				row.Automatic = automaticFindingLocation(task.Documents[i].SHA256, f)
				break
			}
		}
		rows = append(rows, row)
	}
	return rows
}
func (srv *server) attestEvidence(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		revision
		Items []mentor.FindingEvidence `json:"items"`
	}
	return srv.change(w, r, u, mentor.Mentor, &in, &in.revision, func(t *mentor.Task, s *mentor.Stage) error {
		sub, err := s.Submission(r.PathValue("submission"))
		if err != nil {
			return err
		}
		return t.AttestEvidence(sub, in.Items, now())
	})
}
func (srv *server) findingReviews(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	task, s, err := srv.stage(r, u)
	if err != nil {
		return err
	}
	sub, err := s.Submission(r.PathValue("submission"))
	if err != nil {
		return err
	}
	reviews := task.ProofFor(sub.ID).FindingReviews
	if reviews == nil {
		reviews = []mentor.FindingReview{}
	}
	missed := task.ProofFor(sub.ID).MissedFindings
	if missed == nil {
		missed = []mentor.MissedFinding{}
	}
	respond(w, 200, map[string]any{"submission_id": sub.ID, "items": reviews, "missed_findings": missed})
	return nil
}
func (srv *server) assessFindings(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		revision
		Items []mentor.FindingReview `json:"items"`
	}
	return srv.change(w, r, u, mentor.Mentor, &in, &in.revision, func(t *mentor.Task, s *mentor.Stage) error {
		sub, err := s.Submission(r.PathValue("submission"))
		if err != nil {
			return err
		}
		return t.AssessFindings(sub, in.Items, now())
	})
}
func (srv *server) addMissedFinding(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		revision
		Field   string `json:"field"`
		Message string `json:"message"`
		Reason  string `json:"reason"`
	}
	return srv.change(w, r, u, mentor.Mentor, &in, &in.revision, func(t *mentor.Task, s *mentor.Stage) error {
		sub, err := s.Submission(r.PathValue("submission"))
		if err != nil {
			return err
		}
		return t.AddMissedFinding(s, sub, mentor.MissedFinding{Field: in.Field, Message: in.Message, Reason: in.Reason}, now())
	})
}
