package mentor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// WorkloadMetrics counts observed work; missing review durations are never estimated.
type WorkloadMetrics struct {
	Tasks                int     `json:"tasks"`
	ActiveTasks          int     `json:"active_tasks"`
	CompletedTasks       int     `json:"completed_tasks"`
	Queue                int     `json:"queue"`
	WaitingMinutes       float64 `json:"waiting_minutes"`
	OldestWaitingMinutes float64 `json:"oldest_waiting_minutes"`
	Reviews              int     `json:"reviews"`
	Returns              int     `json:"returns"`
	ReviewMinutes        int     `json:"review_minutes"`
	TimedReviews         int     `json:"timed_reviews"`
	TimingCoverage       float64 `json:"timing_coverage"`
}

type TraineeWorkload struct {
	Trainee User `json:"trainee"`
	WorkloadMetrics
}

type WorkloadAnalytics struct {
	AsOf        time.Time         `json:"as_of"`
	Totals      WorkloadMetrics   `json:"totals"`
	Trainees    []TraineeWorkload `json:"trainees"`
	Calculation string            `json:"calculation"`
}

// MentorWorkload expects the caller to supply the mentor's authorized assignments.
// now is explicit so repeated calculations over a snapshot are reproducible.
func MentorWorkload(tasks []Task, now time.Time) WorkloadAnalytics {
	tasks = orderedInsightTasks(tasks)
	out := WorkloadAnalytics{AsOf: now, Trainees: []TraineeWorkload{}, Calculation: "Очередь — последние сдачи этапов in_review без решения. Ожидание — минуты от сдачи до as_of, минимум 0; сумма и максимум по очереди. Проверки и возвраты — решения назначенного наставника. Минуты — только явно записанное время; покрытие = проверки со временем / все проверки (0..1). Завершено — все этапы приняты, пустое задание завершённым не считается."}
	byLogin := map[string]*TraineeWorkload{}
	for _, task := range tasks {
		row := byLogin[task.Trainee.Login]
		if row == nil {
			row = &TraineeWorkload{Trainee: task.Trainee}
			byLogin[task.Trainee.Login] = row
		}
		m := workloadFor(task, now)
		addWorkload(&out.Totals, m)
		addWorkload(&row.WorkloadMetrics, m)
	}
	for _, row := range byLogin {
		finishWorkload(&row.WorkloadMetrics)
		out.Trainees = append(out.Trainees, *row)
	}
	finishWorkload(&out.Totals)
	sort.Slice(out.Trainees, func(i, j int) bool { return out.Trainees[i].Trainee.Login < out.Trainees[j].Trainee.Login })
	return out
}

func workloadFor(task Task, now time.Time) WorkloadMetrics {
	m := WorkloadMetrics{Tasks: 1}
	complete := len(task.Stages) > 0
	for _, stage := range task.Stages {
		complete = complete && stage.Status == Accepted
		if stage.Status == InReview && len(stage.Submissions) > 0 {
			sub := stage.Submissions[len(stage.Submissions)-1]
			if sub.Review == nil {
				m.Queue++
				// A missing timestamp does not imply centuries of waiting.
				if !sub.SubmittedAt.IsZero() {
					wait := now.Sub(sub.SubmittedAt).Minutes()
					if wait < 0 {
						wait = 0
					}
					m.WaitingMinutes += wait
					if wait > m.OldestWaitingMinutes {
						m.OldestWaitingMinutes = wait
					}
				}
			}
		}
		for _, sub := range stage.Submissions {
			if !mentorReviewed(task, sub) || sub.Review.Author != task.Mentor.Login {
				continue
			}
			r := sub.Review
			m.Reviews++
			if r.Decision == Changes {
				m.Returns++
			}
			if r.Minutes != nil && *r.Minutes >= 0 && *r.Minutes <= 1440 {
				m.ReviewMinutes += *r.Minutes
				m.TimedReviews++
			}
		}
	}
	if complete {
		m.CompletedTasks = 1
	} else {
		m.ActiveTasks = 1
	}
	return m
}

func mentorReviewed(task Task, sub Submission) bool {
	r := sub.Review
	if r == nil {
		return false
	}
	assigned := r.AssignedMentor
	if assigned == "" {
		assigned = task.Mentor.Login
	}
	return assigned != "" && r.Author == assigned && (r.Decision == Accepted || r.Decision == Changes)
}

func addWorkload(a *WorkloadMetrics, b WorkloadMetrics) {
	a.Tasks += b.Tasks
	a.ActiveTasks += b.ActiveTasks
	a.CompletedTasks += b.CompletedTasks
	a.Queue += b.Queue
	a.WaitingMinutes += b.WaitingMinutes
	if b.OldestWaitingMinutes > a.OldestWaitingMinutes {
		a.OldestWaitingMinutes = b.OldestWaitingMinutes
	}
	a.Reviews += b.Reviews
	a.Returns += b.Returns
	a.ReviewMinutes += b.ReviewMinutes
	a.TimedReviews += b.TimedReviews
}
func finishWorkload(m *WorkloadMetrics) {
	if m.Reviews > 0 {
		m.TimingCoverage = float64(m.TimedReviews) / float64(m.Reviews)
	}
}

type LearningError struct {
	Key             string `json:"key"`
	SubjectID       string `json:"subject_id"`
	StageID         string `json:"stage_id"`
	StageTitle      string `json:"stage_title"`
	Field           string `json:"field"`
	Source          string `json:"source"`
	Message         string `json:"message"`
	SubmissionCount int    `json:"submission_count"`
	TaskCount       int    `json:"task_count"`
	Recurring       bool   `json:"recurring"`
}

type CompetencyEvidence struct {
	TaskID       string    `json:"task_id"`
	SubmissionID string    `json:"submission_id"`
	ReviewedAt   time.Time `json:"reviewed_at"`
}

type Competency struct {
	Key              string               `json:"key"`
	SubjectID        string               `json:"subject_id"`
	Subject          string               `json:"subject"`
	StageID          string               `json:"stage_id"`
	Title            string               `json:"title"`
	Assigned         int                  `json:"assigned"`
	Accepted         int                  `json:"accepted"`
	AcceptedFirstTry int                  `json:"accepted_first_try"`
	Returns          int                  `json:"returns"`
	ConfirmedErrors  int                  `json:"confirmed_errors"`
	Evidence         []CompetencyEvidence `json:"evidence"`
}

type LearningRecommendation struct {
	Kind      string   `json:"kind"`
	SubjectID string   `json:"subject_id"`
	StageID   string   `json:"stage_id"`
	Title     string   `json:"title"`
	Reason    string   `json:"reason"`
	TaskIDs   []string `json:"task_ids"`
}

type LearningInsights struct {
	Trainee         User                     `json:"trainee"`
	Errors          []LearningError          `json:"errors"`
	Competencies    []Competency             `json:"competencies"`
	Recommendations []LearningRecommendation `json:"recommendations"`
	Calculation     string                   `json:"calculation"`
}

// TraineeLearning reports evidence of accepted assignment stages, not an assessment
// of general professional qualification. It never uses unconfirmed AI findings.
func TraineeLearning(tasks []Task, login string) LearningInsights {
	tasks = orderedInsightTasks(tasks)
	out := LearningInsights{Trainee: User{Login: login}, Errors: []LearningError{}, Competencies: []Competency{}, Recommendations: []LearningRecommendation{}, Calculation: "Компетенция — этап конкретного снимка шаблона (тема, подразделение, инструкции, поля и критерии). Принято — текущее состояние accepted с решением наставника, назначенного на момент решения. С первого раза — принята первая сдача. Ошибки — только confirm в решении наставника; одинаковые поле, источник и текст в одной сдаче считаются один раз. Повтор — минимум две сдачи. ID замечания и цитата ответа не определяют вид ошибки. Различные тексты не объединяются автоматически. Это свидетельства выполнения учебных этапов, а не аттестация квалификации."}
	competencies := map[string]*Competency{}
	errors := map[string]*LearningError{}
	errorTasks := map[string]map[string]bool{}
	groupTasks := map[string]map[string]bool{}
	reviseTasks := map[string]map[string]bool{}
	practiceTasks := map[string]map[string]bool{}
	for _, task := range tasks {
		if task.Trainee.Login != login {
			continue
		}
		out.Trainee = task.Trainee
		group := learningGroup(task)
		for index, stage := range task.Stages {
			key := digest(group, fmt.Sprint(index), stage.ID)
			c := competencies[key]
			if c == nil {
				c = &Competency{Key: key, SubjectID: task.Part.ID, Subject: task.Part.Name, StageID: stage.ID, Title: stage.Title, Evidence: []CompetencyEvidence{}}
				competencies[key] = c
				groupTasks[key] = map[string]bool{}
				reviseTasks[key] = map[string]bool{}
				practiceTasks[key] = map[string]bool{}
			}
			groupTasks[key][task.ID] = true
			if stage.Status == Working {
				practiceTasks[key][task.ID] = true
			}
			if stage.Status == Changes && len(stage.Submissions) > 0 {
				latest := stage.Submissions[len(stage.Submissions)-1]
				if mentorReviewed(task, latest) && latest.Review.Decision == Changes {
					reviseTasks[key][task.ID] = true
				}
			}
			c.Assigned++
			for i, sub := range stage.Submissions {
				if !mentorReviewed(task, sub) {
					continue
				}
				if sub.Review.Decision == Changes {
					c.Returns++
				}
				if stage.Status == Accepted && sub.Review.Decision == Accepted && i == len(stage.Submissions)-1 {
					c.Accepted++
					if i == 0 {
						c.AcceptedFirstTry++
					}
					c.Evidence = append(c.Evidence, CompetencyEvidence{task.ID, sub.ID, sub.Review.ReviewedAt})
				}
				seen := map[string]bool{}
				for _, f := range sub.Check.Findings {
					if sub.Review.Findings[f.ID] != "confirm" {
						continue
					}
					ek := digest(key, normalizedInsight(f.Field), normalizedInsight(f.Source), normalizedInsight(f.Message))
					if seen[ek] {
						continue
					}
					seen[ek] = true
					e := errors[ek]
					if e == nil {
						e = &LearningError{Key: ek, SubjectID: task.Part.ID, StageID: stage.ID, StageTitle: stage.Title, Field: strings.TrimSpace(f.Field), Source: strings.TrimSpace(f.Source), Message: strings.Join(strings.Fields(f.Message), " ")}
						errors[ek] = e
						errorTasks[ek] = map[string]bool{}
					}
					e.SubmissionCount++
					c.ConfirmedErrors++
					errorTasks[ek][task.ID] = true
				}
			}
		}
	}
	for key, e := range errors {
		e.TaskCount = len(errorTasks[key])
		e.Recurring = e.SubmissionCount >= 2
		out.Errors = append(out.Errors, *e)
	}
	sort.Slice(out.Errors, func(i, j int) bool {
		if out.Errors[i].SubmissionCount != out.Errors[j].SubmissionCount {
			return out.Errors[i].SubmissionCount > out.Errors[j].SubmissionCount
		}
		return out.Errors[i].Key < out.Errors[j].Key
	})
	for key, c := range competencies {
		sort.Slice(c.Evidence, func(i, j int) bool {
			if c.Evidence[i].TaskID != c.Evidence[j].TaskID {
				return c.Evidence[i].TaskID < c.Evidence[j].TaskID
			}
			return c.Evidence[i].SubmissionID < c.Evidence[j].SubmissionID
		})
		out.Competencies = append(out.Competencies, *c)
		if len(reviseTasks[key]) > 0 {
			out.Recommendations = append(out.Recommendations, LearningRecommendation{"revise", c.SubjectID, c.StageID, "Разобрать замечания по этапу «" + c.Title + "»", fmt.Sprintf("Заданий на доработке — %d. Перед повторной сдачей сверьте ответ с комментариями наставника и критериями.", len(reviseTasks[key])), sortedInsightKeys(reviseTasks[key])})
		}
		if len(practiceTasks[key]) > 0 {
			out.Recommendations = append(out.Recommendations, LearningRecommendation{"practice", c.SubjectID, c.StageID, "Выполнить этап «" + c.Title + "»", fmt.Sprintf("Доступно заданий — %d. Этап принят в %d из %d заданий. Сверьте результат с критериями перед сдачей.", len(practiceTasks[key]), c.Accepted, c.Assigned), sortedInsightKeys(practiceTasks[key])})
		}
		if c.Accepted == c.Assigned {
			out.Recommendations = append(out.Recommendations, LearningRecommendation{"advance", c.SubjectID, c.StageID, "Продолжить обучение после этапа «" + c.Title + "»", "Наставник принял этот этап во всех назначенных заданиях по шаблону. Перейдите к следующему доступному этапу или обсудите новое задание.", sortedInsightKeys(groupTasks[key])})
		}
	}
	for _, e := range out.Errors {
		if e.Recurring {
			out.Recommendations = append(out.Recommendations, LearningRecommendation{"repeat_error", e.SubjectID, e.StageID, "Повторить тему «" + e.StageTitle + "»", fmt.Sprintf("Наставник подтвердил замечание «%s» в %d сдачах. Сверьтесь с источником [%s] и разберите дополнительный пример с наставником.", e.Message, e.SubmissionCount, e.Source), sortedInsightKeys(errorTasks[e.Key])})
		}
	}
	sort.Slice(out.Competencies, func(i, j int) bool { return out.Competencies[i].Key < out.Competencies[j].Key })
	priority := map[string]int{"revise": 0, "repeat_error": 1, "practice": 2, "advance": 3}
	sort.Slice(out.Recommendations, func(i, j int) bool {
		a, b := out.Recommendations[i], out.Recommendations[j]
		if priority[a.Kind] != priority[b.Kind] {
			return priority[a.Kind] < priority[b.Kind]
		}
		if a.SubjectID != b.SubjectID {
			return a.SubjectID < b.SubjectID
		}
		if a.StageID != b.StageID {
			return a.StageID < b.StageID
		}
		if a.Title != b.Title {
			return a.Title < b.Title
		}
		if a.Reason != b.Reason {
			return a.Reason < b.Reason
		}
		return strings.Join(a.TaskIDs, "\x00") < strings.Join(b.TaskIDs, "\x00")
	})
	return out
}

func learningGroup(task Task) string {
	type stageSpec struct {
		Instruction Instruction
		Criteria    []string
		RequireFile bool
	}
	stages := make([]stageSpec, 0, len(task.Stages))
	for _, s := range task.Stages {
		stages = append(stages, stageSpec{s.Instruction, s.Criteria, s.RequireFile})
	}
	encoded, _ := json.Marshal(struct {
		SubjectID, Subject, Department string
		Stages                         []stageSpec
	}{task.Part.ID, task.Part.Name, task.Department, stages})
	return digest(string(encoded))
}
func digest(values ...string) string {
	b, _ := json.Marshal(values)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func normalizedInsight(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func sortedInsightKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
func orderedInsightTasks(tasks []Task) []Task {
	out := append([]Task(nil), tasks...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
