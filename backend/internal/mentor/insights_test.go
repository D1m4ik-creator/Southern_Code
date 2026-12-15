package mentor

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func insightFixture() Task {
	return Task{ID: "a", Part: Part{ID: "diagram", Name: "Схема"}, Department: "Обучение", Mentor: User{Login: "mentor", Role: Mentor}, Trainee: User{Login: "trainee", Role: Trainee}, Stages: []Stage{{Instruction: Instruction{ID: "step-1", Title: "Схема процесса", Instructions: "Постройте схему"}, Criteria: []string{"Проверить переходы"}, Status: Working}}}
}

func insightSubmission(id, decision string, minutes *int, findings []Finding) Submission {
	sub := Submission{ID: id, Check: Check{Findings: findings}}
	if decision != "" {
		sub.Review = &Review{Author: "mentor", ReviewInput: ReviewInput{Decision: decision, Minutes: minutes, Findings: map[string]string{}}}
		for _, f := range findings {
			sub.Review.Findings[f.ID] = "confirm"
		}
	}
	return sub
}

func TestMentorWorkloadObservedTimeAndCurrentQueue(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	a := insightFixture()
	a.Stages[0].Status = InReview
	zero := 0
	seven := 7
	a.Stages[0].Submissions = []Submission{insightSubmission("old", Changes, &zero, nil), insightSubmission("review", Changes, nil, nil), insightSubmission("pending", "", nil, nil)}
	a.Stages[0].Submissions[2].SubmittedAt = now.Add(-30 * time.Minute)
	b := insightFixture()
	b.ID = "b"
	b.Trainee.Login = "second"
	b.Stages[0].Status = Accepted
	b.Stages[0].Submissions = []Submission{insightSubmission("accepted", Accepted, &seven, nil)}
	out := MentorWorkload([]Task{a, b}, now)
	m := out.Totals
	if m.Tasks != 2 || m.ActiveTasks != 1 || m.CompletedTasks != 1 || m.Queue != 1 || m.WaitingMinutes != 30 || m.OldestWaitingMinutes != 30 || m.Reviews != 3 || m.Returns != 2 || m.ReviewMinutes != 7 || m.TimedReviews != 2 || m.TimingCoverage != float64(2)/3 {
		t.Fatalf("unexpected workload: %+v", m)
	}
	if len(out.Trainees) != 2 || out.Trainees[0].Trainee.Login != "second" || out.Trainees[1].Queue != 1 {
		t.Fatalf("unexpected trainees: %+v", out.Trainees)
	}
	if !reflect.DeepEqual(out, MentorWorkload([]Task{b, a}, now)) {
		t.Fatal("task ordering changes output")
	}
	if a.Stages[0].Submissions[2].Review != nil {
		t.Fatal("input mutated")
	}
}

func TestWorkloadMissingFutureTimesAndUntrustedReviews(t *testing.T) {
	now := time.Now()
	a := insightFixture()
	a.Stages[0].Status = InReview
	a.Stages[0].Submissions = []Submission{insightSubmission("pending", "", nil, nil)}
	if m := MentorWorkload([]Task{a}, now).Totals; m.Queue != 1 || m.WaitingMinutes != 0 {
		t.Fatalf("zero timestamp: %+v", m)
	}
	a.Stages[0].Submissions[0].SubmittedAt = now.Add(time.Hour)
	if m := MentorWorkload([]Task{a}, now).Totals; m.WaitingMinutes != 0 {
		t.Fatalf("future timestamp: %+v", m)
	}
	a.Stages[0].Submissions[0] = insightSubmission("forged", Changes, nil, nil)
	a.Stages[0].Submissions[0].Review.Author = "someone"
	if m := MentorWorkload([]Task{a}, now).Totals; m.Reviews != 0 || m.TimingCoverage != 0 {
		t.Fatalf("untrusted review: %+v", m)
	}
}

func TestLearningConfirmedErrorsDeduplicatedAndRepeated(t *testing.T) {
	a := insightFixture()
	a.Stages[0].Status = Accepted
	fs := []Finding{{ID: "rule-1", Field: "result", Source: "criteria", Message: "Подпишите переход"}, {ID: "duplicate", Field: "result", Source: "criteria", Message: "  Подпишите   переход "}, {ID: "other", Field: "result", Source: "criteria", Message: "Укажите начало"}, {ID: "dismissed", Field: "result", Message: "Не подтверждено"}}
	first := insightSubmission("one", Changes, nil, fs)
	first.Review.Findings["dismissed"] = "dismiss"
	second := insightSubmission("two", Accepted, nil, []Finding{{ID: "new-id", Field: "result", Source: "criteria", Message: "Подпишите переход"}})
	a.Stages[0].Submissions = []Submission{first, second, insightSubmission("unreviewed", "", nil, []Finding{{ID: "ai", Message: "Только ИИ"}})}
	// An accepted state alone is not evidence when the latest submission was not accepted.
	out := TraineeLearning([]Task{a}, "trainee")
	if len(out.Errors) != 2 || out.Errors[0].SubmissionCount != 2 || out.Errors[0].TaskCount != 1 || !out.Errors[0].Recurring {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	if out.Competencies[0].Accepted != 0 || out.Competencies[0].ConfirmedErrors != 3 {
		t.Fatalf("unexpected competency: %+v", out.Competencies)
	}
	a.Stages[0].Submissions = a.Stages[0].Submissions[:2]
	out = TraineeLearning([]Task{a}, "trainee")
	if c := out.Competencies[0]; c.Accepted != 1 || c.AcceptedFirstTry != 0 || c.Returns != 1 || len(c.Evidence) != 1 || c.Evidence[0].SubmissionID != "two" {
		t.Fatalf("unexpected evidence: %+v", c)
	}
	found := false
	for _, r := range out.Recommendations {
		if r.Kind == "repeat_error" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing repeated error recommendation")
	}
}

func TestLearningTemplateIsolationFilteringAndDeterminism(t *testing.T) {
	a := insightFixture()
	a.Stages[0].Status = Accepted
	a.Stages[0].Submissions = []Submission{insightSubmission("one", Accepted, nil, []Finding{{ID: "1", Message: "Ошибка"}})}
	b := insightFixture()
	b.ID = "b"
	b.Stages[0].Instructions = "Совсем другая инструкция"
	b.Stages[0].Submissions = []Submission{insightSubmission("two", Changes, nil, []Finding{{ID: "2", Message: "Ошибка"}})}
	foreign := insightFixture()
	foreign.ID = "c"
	foreign.Trainee.Login = "foreign"
	out := TraineeLearning([]Task{a, b, foreign}, "trainee")
	if len(out.Competencies) != 2 || len(out.Errors) != 2 {
		t.Fatalf("different templates mixed: %+v", out)
	}
	for _, e := range out.Errors {
		if e.Recurring {
			t.Fatal("different templates created false repetition")
		}
	}
	if !reflect.DeepEqual(out, TraineeLearning([]Task{foreign, b, a}, "trainee")) {
		t.Fatal("non-deterministic output")
	}
	for i := 0; i < 20; i++ {
		if !reflect.DeepEqual(out, TraineeLearning([]Task{a, b, foreign}, "trainee")) {
			t.Fatal("map order changed output")
		}
	}
	if c := out.Competencies[0]; c.Accepted > 0 && c.AcceptedFirstTry != 1 {
		t.Fatal("first acceptance not counted")
	}
}

func TestEmptyInsightsAreSerializableArrays(t *testing.T) {
	out := TraineeLearning(nil, "unknown")
	if out.Trainee.Login != "unknown" || out.Errors == nil || out.Competencies == nil || out.Recommendations == nil {
		t.Fatalf("unexpected empty output: %+v", out)
	}
	if _, err := json.Marshal(out); err != nil {
		t.Fatal(err)
	}
	w := MentorWorkload(nil, time.Time{})
	if w.Trainees == nil || w.Totals.Tasks != 0 || w.Totals.TimingCoverage != 0 {
		t.Fatalf("unexpected empty workload: %+v", w)
	}
}

func TestLearningRecommendationsFollowCurrentStatesAndPriority(t *testing.T) {
	makeTask := func(id, status string) Task {
		a := insightFixture()
		a.ID = id
		a.Stages[0].Status = status
		return a
	}
	locked := makeTask("locked", Locked)
	pending := makeTask("pending", InReview)
	pending.Stages[0].Submissions = []Submission{insightSubmission("waiting", "", nil, nil)}
	if got := TraineeLearning([]Task{locked, pending}, "trainee"); len(got.Recommendations) != 0 {
		t.Fatalf("recommendations for unavailable stages: %+v", got.Recommendations)
	}
	working := makeTask("working", Working)
	// An older return must not create a current revise recommendation.
	working.Stages[0].Submissions = []Submission{insightSubmission("old", Changes, nil, nil)}
	got := TraineeLearning([]Task{working, pending, locked}, "trainee")
	if len(got.Recommendations) != 1 || got.Recommendations[0].Kind != "practice" || !reflect.DeepEqual(got.Recommendations[0].TaskIDs, []string{"working"}) {
		t.Fatalf("old return treated as current: %+v", got.Recommendations)
	}
	revise := makeTask("revise", Changes)
	f := []Finding{{ID: "error", Field: "result", Source: "criteria", Message: "Проверьте переход"}}
	revise.Stages[0].Submissions = []Submission{insightSubmission("r1", Changes, nil, f), insightSubmission("r2", Changes, nil, f)}
	accepted := makeTask("accepted", Accepted)
	accepted.Stages[0].Instructions = "Другой шаблон"
	accepted.Stages[0].Submissions = []Submission{insightSubmission("accepted", Accepted, nil, nil)}
	got = TraineeLearning([]Task{working, revise, pending, locked, accepted}, "trainee")
	want := []string{"revise", "repeat_error", "practice", "advance"}
	kinds := []string{}
	for _, r := range got.Recommendations {
		kinds = append(kinds, r.Kind)
		if r.Kind == "revise" && !reflect.DeepEqual(r.TaskIDs, []string{"revise"}) {
			t.Fatalf("revise includes closed returns: %+v", r)
		}
	}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("recommendation order: got %v, want %v", kinds, want)
	}
}

func TestHistoricalMentorRequiresAssignmentAtDecision(t *testing.T) {
	task := insightFixture()
	task.Mentor.Login = "newmentor"
	task.Stages[0].Status = Accepted
	sub := insightSubmission("one", Accepted, nil, nil)
	task.Stages[0].Submissions = []Submission{sub}
	if c := TraineeLearning([]Task{task}, "trainee").Competencies[0]; c.Accepted != 0 {
		t.Fatal("unassigned author trusted")
	}
	task.Stages[0].Submissions[0].Review.AssignedMentor = "mentor"
	if c := TraineeLearning([]Task{task}, "trainee").Competencies[0]; c.Accepted != 1 {
		t.Fatal("historical assignment lost")
	}
	task.Stages[0].Submissions[0].Review.Author = "forged"
	if c := TraineeLearning([]Task{task}, "trainee").Competencies[0]; c.Accepted != 0 {
		t.Fatal("forged author trusted")
	}
}
