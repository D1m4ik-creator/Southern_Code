package mentor

import (
	"fmt"
	"strings"
	"time"
)

type Progress struct {
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Part            string     `json:"subject"`
	Department      string     `json:"department"`
	Trainee         User       `json:"trainee"`
	Status          string     `json:"status"`
	StageID         string     `json:"stage_id,omitempty"`
	StageTitle      string     `json:"stage_title,omitempty"`
	Accepted        int        `json:"accepted"`
	Total           int        `json:"total"`
	Help            string     `json:"help,omitempty"`
	LastFeedback    string     `json:"last_feedback,omitempty"`
	AwaitingSince   *time.Time `json:"awaiting_since,omitempty"`
	PendingFindings int        `json:"pending_findings"`
	Revisions       int        `json:"revisions"`
	Returns         int        `json:"returns"`
	Confirmed       int        `json:"confirmed_findings"`
	ReviewMinutes   int        `json:"review_minutes"`
	TimedReviews    int        `json:"timed_reviews"`
	TotalReviews    int        `json:"total_reviews"`
	Version         int64      `json:"version"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
}

func (t *Task) Progress() Progress {
	p := Progress{ID: t.ID, Title: t.Title, Part: t.Part.Name, Department: t.Department, Trainee: t.Trainee, Total: len(t.Stages), Status: Completed,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, CompletedAt: t.CompletedAt, Version: t.Version}
	current := t.Current()
	if current != nil {
		p.StageID, p.StageTitle, p.Status, p.Help = current.ID, current.Title, current.Status, current.Help
		if current.Status == InReview {
			sub := current.Latest()
			p.AwaitingSince = &sub.SubmittedAt
			p.PendingFindings = len(sub.Check.Findings)
		}
	}
	for i := range t.Stages {
		stage := &t.Stages[i]
		if stage.Status == Accepted {
			p.Accepted++
		}
		p.Revisions += len(stage.Submissions)
		for _, sub := range stage.Submissions {
			review := sub.Review
			if review == nil {
				continue
			}
			p.TotalReviews++
			if review.Decision == Changes {
				p.Returns++
				if stage == current {
					p.LastFeedback = review.Comment
				}
			}
			if review.Minutes != nil {
				p.ReviewMinutes += *review.Minutes
				p.TimedReviews++
			}
			for _, decision := range review.Findings {
				if decision == "confirm" {
					p.Confirmed++
				}
			}
		}
	}
	return p
}

// Export is a self-contained review packet for workspaces without a live connector.
func (t Task) Export() string {
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\n%s\n\n%s. Тема — %s. Стажёр — %s. Наставник — %s.\n\n", t.Title, t.Description, t.Department, t.Part.Name, t.Trainee.Name, t.Mentor.Name)
	if t.Variant != "" {
		fmt.Fprintf(&out, "Исполнение — %s. Основание — %s.\n\n", t.Variant, t.VariantBasis)
	}
	out.WriteString("## Источники и критерии\n\n")
	for _, src := range t.Part.Sources {
		fmt.Fprintf(&out, "- [%s] %s. %s\n", src.ID, src.Reference, src.Text)
	}
	for _, d := range t.Documents {
		fmt.Fprintf(&out, "- Вложение %s (%s). %s\n", d.Name, d.ID, d.Excerpt)
	}
	for _, s := range t.Stages {
		fmt.Fprintf(&out, "\n## %s (%s)\n\n%s\n", s.Title, s.Status, s.Instructions)
		if s.Help != "" {
			fmt.Fprintf(&out, "\nЗапрос помощи — %s\n", s.Help)
		}
		for i, sub := range s.Submissions {
			fmt.Fprintf(&out, "\n### Версия %d · %s\n\n", i+1, sub.SubmittedAt.Format(time.RFC3339))
			for _, f := range s.Fields {
				fmt.Fprintf(&out, "- %s — %s\n", f.Label, sub.Work.Fields[f.ID])
			}
			fmt.Fprintf(&out, "\nПредварительная проверка (%s) — %s\n\n", sub.Check.Mode, sub.Check.Summary)
			for _, f := range sub.Check.Findings {
				decision := "ожидает решения"
				if sub.Review != nil {
					decision = sub.Review.Findings[f.ID]
				}
				fmt.Fprintf(&out, "- [%s] %s. Источник [%s]. Решение — %s.\n", f.Origin, f.Message, f.Source, decision)
			}
			for _, src := range sub.Check.Sources {
				fmt.Fprintf(&out, "- [%s] %s. %s\n", src.ID, src.Reference, src.Text)
			}
			if sub.Review != nil {
				fmt.Fprintf(&out, "\nРешение наставника — %s. %s\n", sub.Review.Decision, sub.Review.Comment)
			}
		}
		for _, comment := range s.Comments {
			fmt.Fprintf(&out, "\n%s — %s\n", comment.Author, comment.Text)
		}
	}
	return out.String()
}

type Turn struct {
	ID          int64     `json:"id"`
	TaskVersion int64     `json:"task_version"`
	Question    string    `json:"question"`
	DocumentID  string    `json:"document_id,omitempty"`
	Answer      string    `json:"answer"`
	Mode        string    `json:"mode"`
	Sources     []Source  `json:"sources"`
	CreatedAt   time.Time `json:"created_at"`
}
