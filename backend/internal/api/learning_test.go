package api

import (
	"net/url"
	"slices"
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func TestLearningAndReviewHistory(t *testing.T) {
	w := setup(t)
	const profileURL = apiPrefix + "/trainees/trainee/learning"
	const planURL = apiPrefix + "/trainees/trainee/plan"
	const workloadURL = apiPrefix + "/analytics/workload"
	var initial learningProfile
	w.request("GET", profileURL, w.traineeToken, nil, 200, &initial)
	if initial.Trainee.Role != mentor.Trainee || initial.Path.Plan.Version != 0 || initial.Path.Tasks == nil || initial.Errors == nil {
		t.Fatal("missing initial profile")
	}
	w.request("POST", apiPrefix+"/trainees", w.mentorToken, map[string]string{"login": "other", "name": "Другой", "password": "testing-other"}, 201, nil)
	other := w.login("other")
	w.request("GET", profileURL, other, nil, 404, nil)
	w.request("GET", workloadURL, w.traineeToken, nil, 403, nil)
	w.request("PUT", planURL, w.traineeToken, nil, 403, nil)
	w.request("GET", profileURL, "", nil, 401, nil)
	later := w.assign("shaft-2")
	task := w.assign("shaft-1")
	in := mentor.Plan{Goal: " Научиться читать чертёж ", TaskIDs: []string{task.ID, task.ID}}
	w.request("PUT", planURL, w.mentorToken, in, 422, nil)
	in.TaskIDs = []string{task.ID}
	w.request("PUT", apiPrefix+"/trainees/other/plan", w.mentorToken, in, 422, nil)
	var path mentor.Path
	w.request("PUT", planURL, w.mentorToken, in, 200, &path)
	if path.Plan.Version != 1 || path.NextTaskID != task.ID || len(path.Tasks) != 2 || path.Tasks[1].ID != later.ID {
		t.Fatalf("plan %+v", path)
	}
	w.request("PUT", planURL, w.mentorToken, in, 409, nil)
	in.Version = 1
	w.request("PUT", planURL, w.mentorToken, in, 200, &path)
	if path.Plan.Version != 2 {
		t.Fatal("version after update")
	}
	versions := stageURL(&task) + "/versions"
	w.request("GET", versions, other, nil, 404, nil)
	for i, material := range []string{"Ст3", "Сталь 20", "38Х2МЮА"} {
		w.mutate(&task, "PUT", "draft", w.traineeToken, map[string]any{"fields": map[string]string{"material": material}})
		w.mutate(&task, "POST", "check", w.traineeToken, nil)
		w.mutate(&task, "POST", "submit", w.traineeToken, nil)
		if i == 0 {
			var pending learningProfile
			w.request("GET", profileURL, w.traineeToken, nil, 200, &pending)
			if pending.Path.NextTaskID != later.ID || len(pending.Errors) != 0 {
				t.Fatal("awaiting review or unconfirmed findings")
			}
			var queue mentor.WorkloadAnalytics
			w.request("GET", workloadURL, w.mentorToken, nil, 200, &queue)
			if queue.Totals.Queue != 1 || queue.Totals.Reviews != 0 {
				t.Fatal("waiting queue")
			}
		}
		if i < 2 {
			w.review(&task, mentor.Changes, "Сверьте материал", false)
		} else {
			w.review(&task, mentor.Accepted, "Проверена марка стали", false)
		}
	}
	var history []mentor.WorkVersion
	w.request("GET", versions, w.traineeToken, nil, 200, &history)
	if len(history) != 3 || history[0].Submission.Work.Fields["material"] != "Ст3" || history[0].Submission.Review.Comment != "Сверьте материал" || history[2].Number != 3 || !slices.Equal(history[2].ChangedFields, []string{"material"}) {
		t.Fatalf("history %+v", history)
	}
	for _, token := range []string{w.traineeToken, w.mentorToken} {
		var p learningProfile
		w.request("GET", profileURL, token, nil, 200, &p)
		if p.Path.Plan.Version != 2 || p.Path.Plan.Goal != "Научиться читать чертёж" || p.Path.NextTaskID != task.ID ||
			!slices.ContainsFunc(p.Errors, func(e mentor.LearningError) bool {
				return e.Field == "material" && e.Recurring && e.SubmissionCount == 2
			}) ||
			!slices.ContainsFunc(p.Competencies, func(c mentor.Competency) bool {
				return c.StageID == "requirements" && c.Accepted == 1 && len(c.Evidence) == 1 && c.Evidence[0].SubmissionID == history[2].Submission.ID
			}) ||
			!slices.ContainsFunc(p.Recommendations, func(r mentor.LearningRecommendation) bool { return r.Kind == "repeat_error" }) {
			t.Fatalf("learning profile %+v", p)
		}
	}
	var work mentor.WorkloadAnalytics
	w.request("GET", workloadURL, w.mentorToken, nil, 200, &work)
	if len(work.Trainees) != 1 || work.Totals.Reviews != 3 || work.Totals.ReviewMinutes != 6 || work.Totals.Returns != 2 || work.Totals.TimingCoverage != 1 || work.Totals.Queue != 0 {
		t.Fatalf("workload %+v", work)
	}
}

func TestKnowledgeAPI(t *testing.T) {
	w := setup(t)
	const path = apiPrefix + "/knowledge"
	input := map[string]any{"title": "Чтение чертежа", "content": "Проверьте основную надпись."}
	w.request("POST", path, w.traineeToken, input, 403, nil)
	w.request("POST", path, w.mentorToken, input, 422, nil)
	input["sources"] = []mentor.KnowledgeSource{{Title: "Вал 1", Reference: "Лист 1, основная надпись"}}
	var article mentor.KnowledgeArticle
	w.request("POST", path, w.mentorToken, input, 201, &article)
	edit := path + "/" + article.ID
	input["version"] = article.Version
	input["title"] = "Материал заготовки"
	w.request("PUT", edit, w.traineeToken, input, 403, nil)
	w.request("PUT", edit, w.mentorToken, input, 200, &article)
	w.request("PUT", edit, w.mentorToken, input, 409, nil)
	for _, q := range []string{"вал 1", "Материал", "основную"} {
		var result []mentor.KnowledgeArticle
		w.request("GET", path+"?q="+url.QueryEscape(q), w.traineeToken, nil, 200, &result)
		if len(result) != 1 || result[0].Version != 2 || result[0].ID != article.ID || result[0].Sources[0].Title != "Вал 1" {
			t.Fatalf("query %q: %+v", q, result)
		}
	}
	for _, q := range []string{"%", "reference"} {
		var result []mentor.KnowledgeArticle
		w.request("GET", path+"?q="+url.QueryEscape(q), w.traineeToken, nil, 200, &result)
		if result == nil || len(result) != 0 {
			t.Fatalf("unexpected result for %q: %+v", q, result)
		}
	}
}
