package api

import (
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func TestFindingReviewsAreScopedPersistentAndVersioned(t *testing.T) {
	w := setup(t)
	task := w.assign("shaft-1")
	stage := task.Current()
	stage.Draft = &mentor.Work{Fields: map[string]string{"contact": "60%"}}
	check := mentor.Rules(&task, stage, now())
	stage.Check = &check
	if err := stage.Submit(now()); err != nil {
		t.Fatal(err)
	}
	doc := mentor.Document{ID: mentor.ID(), Name: "requirements.txt", Author: "mentor", CreatedAt: now(), ContentType: "text/plain"}
	task.Documents = append(task.Documents, doc)
	if err := w.db.Save(t.Context(), &task, []byte("80%")); err != nil {
		t.Fatal(err)
	}
	sub := task.Current().Latest()
	base := stageURL(&task) + "/submissions/" + sub.ID
	in := map[string]any{"version": task.Version, "items": []mentor.FindingReview{{FindingID: sub.Check.Findings[0].ID, Verdict: "advice", Reason: "Совет по оформлению"}}}
	w.request("PUT", base+"/finding-reviews", w.traineeToken, in, 403, nil)
	w.request("PUT", base+"/finding-reviews", w.mentorToken, in, 200, nil)
	w.request("PUT", base+"/finding-reviews", w.mentorToken, in, 409, nil)
	var result struct {
		Items []mentor.FindingReview `json:"items"`
	}
	w.request("GET", base+"/finding-reviews", w.traineeToken, nil, 200, &result)
	if len(result.Items) != 1 || result.Items[0].Verdict != "advice" || result.Items[0].Author != "mentor" {
		t.Fatal("assessment not persisted")
	}
	w.request("GET", stageURL(&task)+"/comparison?from=missing", w.mentorToken, nil, 404, nil)
	var ev struct {
		Items []evidenceRow `json:"items"`
	}
	w.request("GET", base+"/evidence", w.mentorToken, nil, 200, &ev)
	if len(ev.Items) == 0 {
		t.Fatal("evidence list empty")
	}
	link := map[string]any{"finding_id": sub.Check.Findings[0].ID, "document_id": doc.ID, "page": 1, "point": "5", "quote": "80%", "rect": []float64{0, 0, 1, 1}}
	var updated mentor.Task
	w.request("PUT", base+"/evidence", w.mentorToken, map[string]any{"version": task.Version + 1, "items": []any{link}}, 200, &updated)
	w.request("GET", base+"/evidence", w.traineeToken, nil, 200, &ev)
	if ev.Items[0].Attestation == nil || ev.Items[0].LocatorStatus != "mentor_attested" || ev.Items[0].SourceURL != apiPrefix+"/tasks/"+task.ID+"/files/"+doc.ID {
		t.Fatal("missing document link")
	}
	w.request("POST", base+"/missed-findings", w.mentorToken, map[string]any{"version": updated.Version, "field": stage.Fields[0].ID, "message": "Пропуск", "reason": "Проверено"}, 200, nil)
	var assessment struct {
		Missed []mentor.MissedFinding `json:"missed_findings"`
	}
	w.request("GET", base+"/finding-reviews", w.mentorToken, nil, 200, &assessment)
	if len(assessment.Missed) != 1 || assessment.Missed[0].ID == "" {
		t.Fatal("missing correction")
	}
}
