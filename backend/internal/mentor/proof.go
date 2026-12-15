package mentor

import (
	"math"
	"slices"
	"strings"
	"time"
)

type SubmissionProof struct {
	Evidence       []FindingEvidence `json:"evidence,omitempty"`
	FindingReviews []FindingReview   `json:"finding_reviews,omitempty"`
	MissedFindings []MissedFinding   `json:"missed_findings,omitempty"`
}

func (t *Task) ProofFor(submission string) *SubmissionProof {
	if t.Proof != nil && t.Proof[submission] != nil {
		return t.Proof[submission]
	}
	return &SubmissionProof{}
}
func (t *Task) editProof(submission string) *SubmissionProof {
	if t.Proof == nil {
		t.Proof = map[string]*SubmissionProof{}
	}
	if t.Proof[submission] == nil {
		t.Proof[submission] = &SubmissionProof{}
	}
	return t.Proof[submission]
}

// Published evidence is a mentor attestation, never an automatic drawing analysis.
type FindingEvidence struct {
	FindingID  string    `json:"finding_id"`
	DocumentID string    `json:"document_id"`
	Page       int       `json:"page"`
	Point      string    `json:"point"`
	Quote      string    `json:"quote"`
	Rect       []float64 `json:"rect,omitempty"`
	Author     string    `json:"author"`
	AttestedAt time.Time `json:"attested_at"`
}
type FindingReview struct {
	FindingID  string    `json:"finding_id"`
	Verdict    string    `json:"verdict"`
	Reason     string    `json:"reason"`
	Author     string    `json:"author"`
	ReviewedAt time.Time `json:"reviewed_at"`
}
type MissedFinding struct {
	ID        string    `json:"id"`
	Field     string    `json:"field"`
	Message   string    `json:"message"`
	Reason    string    `json:"reason"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Stage) Submission(id string) (*Submission, error) {
	for i := range s.Submissions {
		if s.Submissions[i].ID == id {
			return &s.Submissions[i], nil
		}
	}
	return nil, ErrNotFound
}
func (s *Submission) HasFinding(id string) bool {
	return slices.ContainsFunc(s.Check.Findings, func(f Finding) bool { return f.ID == id })
}
func (t *Task) AttestEvidence(sub *Submission, entries []FindingEvidence, at time.Time) error {
	if len(entries) == 0 || len(entries) > 100 {
		return Invalid("передайте от 1 до 100 ссылок")
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if !sub.HasFinding(e.FindingID) || seen[e.FindingID] {
			return Invalid("неизвестное или повторное замечание")
		}
		seen[e.FindingID] = true
		if e.Page < 1 || e.Page > 10000 || strings.TrimSpace(e.Point) == "" || !ValidText(e.Point, 300) || strings.TrimSpace(e.Quote) == "" || !ValidText(e.Quote, 3000) {
			return Invalid("укажите страницу, пункт и цитату")
		}
		found := slices.ContainsFunc(t.Documents, func(d Document) bool { return d.ID == e.DocumentID })
		if !found {
			return Invalid("документ не принадлежит заданию")
		}
		if len(e.Rect) != 0 {
			if len(e.Rect) != 4 {
				return Invalid("rect должен содержать x, y, width, height")
			}
			for _, v := range e.Rect {
				if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
					return Invalid("координаты rect должны быть в пределах 0..1")
				}
			}
			if e.Rect[2] <= 0 || e.Rect[3] <= 0 || e.Rect[0]+e.Rect[2] > 1 || e.Rect[1]+e.Rect[3] > 1 {
				return Invalid("rect выходит за границы страницы")
			}
		}
	}
	proof := t.editProof(sub.ID)
	for _, e := range entries {
		e.Author = t.Mentor.Login
		e.AttestedAt = at
		i := slices.IndexFunc(proof.Evidence, func(v FindingEvidence) bool { return v.FindingID == e.FindingID })
		if i < 0 {
			proof.Evidence = append(proof.Evidence, e)
		} else {
			proof.Evidence[i] = e
		}
	}
	return nil
}
func (t *Task) AssessFindings(sub *Submission, entries []FindingReview, at time.Time) error {
	if len(entries) == 0 || len(entries) > 100 {
		return Invalid("передайте от 1 до 100 оценок")
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if !sub.HasFinding(e.FindingID) || seen[e.FindingID] {
			return Invalid("неизвестное или повторное замечание")
		}
		seen[e.FindingID] = true
		if !slices.Contains([]string{"confirm", "false_positive", "advice"}, e.Verdict) || strings.TrimSpace(e.Reason) == "" || !ValidText(e.Reason, 2000) {
			return Invalid("укажите confirm, false_positive или advice и причину до 2000 символов")
		}
	}
	proof := t.editProof(sub.ID)
	for _, e := range entries {
		e.Author = t.Mentor.Login
		e.ReviewedAt = at
		i := slices.IndexFunc(proof.FindingReviews, func(v FindingReview) bool { return v.FindingID == e.FindingID })
		if i < 0 {
			proof.FindingReviews = append(proof.FindingReviews, e)
		} else {
			proof.FindingReviews[i] = e
		}
	}
	return nil
}
func (t *Task) AddMissedFinding(stage *Stage, sub *Submission, entry MissedFinding, at time.Time) error {
	if len(t.ProofFor(sub.ID).MissedFindings) >= 100 {
		return Invalid("не более 100 пропущенных ошибок на сдачу")
	}
	if !slices.ContainsFunc(stage.Fields, func(f Field) bool { return f.ID == entry.Field }) || strings.TrimSpace(entry.Message) == "" || !ValidText(entry.Message, 3000) || strings.TrimSpace(entry.Reason) == "" || !ValidText(entry.Reason, 2000) {
		return Invalid("укажите поле этапа, описание ошибки и причину")
	}
	entry.ID = ID()
	entry.Author = t.Mentor.Login
	entry.CreatedAt = at
	proof := t.editProof(sub.ID)
	proof.MissedFindings = append(proof.MissedFindings, entry)
	return nil
}

type FieldDiff struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
	Change string `json:"change"`
}
type SubmissionComparison struct {
	From               string      `json:"from"`
	To                 string      `json:"to"`
	Fields             []FieldDiff `json:"fields"`
	AddedAttachments   []string    `json:"added_attachments"`
	RemovedAttachments []string    `json:"removed_attachments"`
	PreviousReview     *Review     `json:"previous_review,omitempty"`
	Comments           []Comment   `json:"comments"`
}

func CompareSubmissions(stage *Stage, from, to *Submission) SubmissionComparison {
	out := SubmissionComparison{To: to.ID, Fields: []FieldDiff{}, AddedAttachments: []string{}, RemovedAttachments: []string{}, Comments: []Comment{}}
	previous := Work{Fields: map[string]string{}}
	if from != nil {
		out.From = from.ID
		previous = from.Work
		out.PreviousReview = from.Review
	}
	keys := []string{}
	for k := range previous.Fields {
		keys = append(keys, k)
	}
	for k := range to.Work.Fields {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		a, old := previous.Fields[k]
		b, new := to.Work.Fields[k]
		if old == new && a == b {
			continue
		}
		change := "modified"
		if !old {
			change = "added"
		}
		if !new {
			change = "removed"
		}
		out.Fields = append(out.Fields, FieldDiff{k, a, b, change})
	}
	for _, id := range to.Work.Attachments {
		if !slices.Contains(previous.Attachments, id) {
			out.AddedAttachments = append(out.AddedAttachments, id)
		}
	}
	for _, id := range previous.Attachments {
		if !slices.Contains(to.Work.Attachments, id) {
			out.RemovedAttachments = append(out.RemovedAttachments, id)
		}
	}
	for _, c := range stage.Comments {
		if !c.CreatedAt.After(to.SubmittedAt) && (from == nil || !c.CreatedAt.Before(from.SubmittedAt)) {
			out.Comments = append(out.Comments, c)
		}
	}
	return out
}
