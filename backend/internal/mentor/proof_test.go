package mentor

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestProofValidationAndPublication(t *testing.T) {
	at := time.Now().UTC()
	task := Task{Mentor: User{Login: "mentor"}, Documents: []Document{{ID: "doc", SHA256: "original"}}}
	sub := Submission{ID: "sub", Check: Check{Findings: []Finding{{ID: "f", Field: "contact"}}}}
	good := FindingEvidence{FindingID: "f", DocumentID: "doc", Page: 1, Point: "5", Quote: "80%", Rect: []float64{.1, .2, .3, .4}, Author: "forged"}
	bad := good
	bad.DocumentID = "foreign"
	if task.AttestEvidence(&sub, []FindingEvidence{bad}, at) == nil || task.Proof != nil {
		t.Fatal("foreign evidence accepted")
	}
	bad = good
	bad.Rect = []float64{.9, .2, .3, .4}
	if task.AttestEvidence(&sub, []FindingEvidence{bad}, at) == nil {
		t.Fatal("overflow accepted")
	}
	if err := task.AttestEvidence(&sub, []FindingEvidence{good}, at); err != nil {
		t.Fatal(err)
	}
	entries := []FindingReview{{FindingID: "f", Verdict: "advice", Reason: "Рекомендация"}}
	if err := task.AssessFindings(&sub, entries, at); err != nil {
		t.Fatal(err)
	}
	entries[0].FindingID = "absent"
	if task.AssessFindings(&sub, entries, at) == nil {
		t.Fatal("unknown finding accepted")
	}
	proof := task.ProofFor("sub")
	if proof.Evidence[0].Author != "mentor" || proof.FindingReviews[0].Verdict != "advice" {
		t.Fatal("identity or assessment lost")
	}
	raw, _ := json.Marshal(task)
	var restored Task
	if err := json.Unmarshal(raw, &restored); err != nil || len(restored.ProofFor("sub").Evidence) != 1 {
		t.Fatal("proof not persistent")
	}
	for _, role := range []string{Mentor, Trainee} {
		raw, _ = json.Marshal(task.For(User{Role: role}))
		if strings.Contains(string(raw), "attested_at") {
			t.Fatal("proof leaked outside dedicated endpoint")
		}
	}
}
func TestComparisonPreservesDeletedAndEmptyFields(t *testing.T) {
	at := time.Now().UTC()
	a := Submission{ID: "old", Work: Work{Fields: map[string]string{"contact": "60%", "removed": "", "unchanged": "ok"}, Attachments: []string{"a"}}, SubmittedAt: at, Review: &Review{ReviewInput: ReviewInput{Comment: "Сверить п.5"}}}
	b := Submission{ID: "new", Work: Work{Fields: map[string]string{"contact": "80%", "added": "", "unchanged": "ok"}, Attachments: []string{"b"}}, SubmittedAt: at.Add(time.Hour)}
	stage := Stage{Comments: []Comment{{Text: "до", CreatedAt: at.Add(-time.Hour)}, {Text: "между", CreatedAt: at.Add(time.Minute)}, {Text: "после", CreatedAt: at.Add(2 * time.Hour)}}}
	diff := CompareSubmissions(&stage, &a, &b)
	if len(diff.Fields) != 3 || diff.Fields[0].Change != "added" || diff.Fields[2].Change != "removed" || len(diff.Comments) != 1 || diff.PreviousReview.Comment != "Сверить п.5" || diff.AddedAttachments[0] != "b" || diff.RemovedAttachments[0] != "a" {
		t.Fatalf("bad comparison: %+v", diff)
	}
}
