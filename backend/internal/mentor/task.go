package mentor

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	Admin   = "admin"
	Mentor  = "mentor"
	Trainee = "trainee"

	Locked    = "locked"
	Working   = "working"
	InReview  = "in_review"
	Changes   = "changes_requested"
	Accepted  = "accepted"
	Completed = "completed"
)

var (
	ErrConflict  = errors.New("версия задания изменилась, обновите карточку")
	ErrNotFound  = errors.New("объект не найден")
	ErrForbidden = errors.New("действие недоступно для этой роли")
	ErrState     = errors.New("действие недоступно на этом этапе")
	ErrInvalid   = errors.New("проверьте входные данные")
)

var loginPattern = regexp.MustCompile(`^[a-z][a-z0-9._-]{2,39}$`)

func ValidLogin(login string) bool { return loginPattern.MatchString(login) }

func ID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func Invalid(reason string) error { return fmt.Errorf("%w: %s", ErrInvalid, reason) }

func ValidText(s string, maxLength int) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= maxLength
}

type User struct {
	Login string `json:"login"`
	Name  string `json:"name"`
	Role  string `json:"role"`
}

type Task struct {
	RestoredAt   *time.Time                  `json:"restored_at,omitempty"`
	RestoredFrom int64                       `json:"restored_from,omitempty"`
	DueAt        *time.Time                  `json:"due_at,omitempty"`
	Proof        map[string]*SubmissionProof `json:"proof,omitempty"`
	ReviewTimers map[string]*ReviewTimer     `json:"review_timers,omitempty"`
	ID           string                      `json:"id"`
	Title        string                      `json:"title"`
	Description  string                      `json:"description"`
	Mentor       User                        `json:"mentor"`
	Trainee      User                        `json:"trainee"`
	Part         Part                        `json:"context"`
	Department   string                      `json:"department"`
	Variant      string                      `json:"confirmed_variant,omitempty"`
	VariantBasis string                      `json:"variant_basis,omitempty"`
	Version      int64                       `json:"version"`
	CreatedAt    time.Time                   `json:"created_at"`
	UpdatedAt    time.Time                   `json:"updated_at"`
	CompletedAt  *time.Time                  `json:"completed_at,omitempty"`
	Stages       []Stage                     `json:"stages"`
	Documents    []Document                  `json:"documents"`
}

type Document struct {
	Revision    string    `json:"revision,omitempty"`
	Supersedes  string    `json:"supersedes,omitempty"`
	RootID      string    `json:"root_id,omitempty"`
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	Size        int       `json:"size"`
	SHA256      string    `json:"sha256"`
	Excerpt     string    `json:"excerpt,omitempty"`
	StageID     string    `json:"stage_id,omitempty"`
	Author      string    `json:"author"`
	CreatedAt   time.Time `json:"created_at"`
}

type Stage struct {
	Instruction
	Hints         map[string][]Hint `json:"hints,omitempty"`
	Criteria      []string          `json:"criteria,omitempty"`
	RequireFile   bool              `json:"require_file,omitempty"`
	Status        string            `json:"status"`
	Help          string            `json:"help,omitempty"`
	HelpAt        *time.Time        `json:"help_at,omitempty"`
	Draft         *Work             `json:"draft,omitempty"`
	Check         *Check            `json:"check,omitempty"`
	Submissions   []Submission      `json:"submissions"`
	Comments      []Comment         `json:"comments"`
	FeedbackDraft string            `json:"feedback_draft,omitempty"`
}

type Work struct {
	Fields      map[string]string `json:"fields"`
	Attachments []string          `json:"attachments,omitempty"`
}

type Comment struct {
	Author    string    `json:"author"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

type Submission struct {
	ID          string    `json:"id"`
	Work        Work      `json:"work"`
	Check       Check     `json:"check"`
	SubmittedAt time.Time `json:"submitted_at"`
	Review      *Review   `json:"review,omitempty"`
}

type ReviewInput struct {
	Decision    string            `json:"decision"`
	Comment     string            `json:"comment"`
	Findings    map[string]string `json:"findings"`
	UseFeedback bool              `json:"use_feedback,omitempty"`
	Minutes     *int              `json:"minutes,omitempty"`
}

type Review struct {
	ReviewInput
	Author         string    `json:"author"`
	AssignedMentor string    `json:"assigned_mentor,omitempty"`
	ReviewedAt     time.Time `json:"reviewed_at"`
}

func NewTask(title, description string, template Template, mentor, trainee User, now time.Time) (*Task, error) {
	part, isPlant := LookupPart(template.ID)
	title = strings.TrimSpace(title)
	if title == "" || !ValidText(title, 180) || !ValidText(description, 4000) {
		return nil, Invalid("укажите название до 180 символов и описание до 4000")
	}
	if mentor.Role != Mentor || trainee.Role != Trainee {
		return nil, ErrForbidden
	}
	t := &Task{ID: ID(), Title: title, Description: strings.TrimSpace(description), Mentor: mentor, Trainee: trainee, Part: part, Version: 1, CreatedAt: now, UpdatedAt: now, Documents: []Document{}}
	t.Department = template.Department
	if isPlant {
		if part.ID == "shaft-1" {
			t.Variant = "00"
			t.VariantBasis = "Техническое задание, исходные данные"
		}
		for _, step := range Instructions(part) {
			t.Stages = append(t.Stages, Stage{Instruction: step})
		}
	} else {
		if err := template.Validate(); err != nil {
			return nil, err
		}
		t.Part, t.Stages = template.instantiate()
	}
	for i := range t.Stages {
		stage := &t.Stages[i]
		stage.Status = Locked
		stage.Submissions = []Submission{}
		stage.Comments = []Comment{}
	}
	t.Stages[0].Status = Working
	return t, nil
}

func (t *Task) Stage(id string) (*Stage, error) {
	for i := range t.Stages {
		if t.Stages[i].ID == id {
			return &t.Stages[i], nil
		}
	}
	return nil, ErrNotFound
}

func (t *Task) Current() *Stage {
	for i := range t.Stages {
		if t.Stages[i].Status != Accepted {
			return &t.Stages[i]
		}
	}
	return nil
}

// An unconfirmed mentor suggestion must stay private in every trainee-facing response.
func (t *Task) For(user User) Task {
	out := *t
	out.Proof = nil
	out.ReviewTimers = nil
	out.Stages = slices.Clone(t.Stages)
	if user.Role != Mentor {
		for i := range out.Stages {
			out.Stages[i].FeedbackDraft = ""
		}
	}
	return out
}

func (s *Stage) Editable() bool { return s.Status == Working || s.Status == Changes }
func (s *Stage) Latest() *Submission {
	if len(s.Submissions) == 0 {
		return nil
	}
	return &s.Submissions[len(s.Submissions)-1]
}

func (t *Task) SetVariant(variant, basis string) error {
	first := &t.Stages[0]
	if t.Part.ID != "shaft-2" || (!first.Editable() && first.Status != InReview) {
		return ErrState
	}
	basis = strings.TrimSpace(basis)
	if !slices.Contains(t.Part.Variants, variant) || basis == "" || !ValidText(basis, 800) {
		return Invalid("укажите исполнение из таблицы и основание выбора")
	}
	t.Variant = variant
	t.VariantBasis = basis
	first.Check = nil
	return nil
}

func (t *Task) SaveDraft(s *Stage, work Work) error {
	if !s.Editable() {
		return ErrState
	}
	if work.Fields == nil || len(work.Attachments) > 8 {
		return Invalid("ожидается объект fields и до 8 вложений")
	}
	for key, v := range work.Fields {
		if !slices.ContainsFunc(s.Fields, func(f Field) bool { return f.ID == key }) || !ValidText(v, 3000) {
			return Invalid("неизвестное поле этапа или значение длиннее 3000 символов")
		}
		work.Fields[key] = strings.TrimSpace(v)
	}
	seen := map[string]bool{}
	for _, id := range work.Attachments {
		if seen[id] || !slices.ContainsFunc(t.Documents, func(d Document) bool { return d.ID == id && d.StageID == s.ID && d.Author == t.Trainee.Login }) {
			return Invalid("вложение не найдено на этом этапе или указано дважды")
		}
		seen[id] = true
	}
	s.Draft = &work
	s.Check = nil
	return nil
}

func (s *Stage) Submit(now time.Time) error {
	if !s.Editable() || s.Draft == nil || s.Check == nil {
		return ErrState
	}
	s.Submissions = append(s.Submissions, Submission{ID: ID(), Work: *s.Draft, Check: *s.Check, SubmittedAt: now})
	s.Status = InReview
	s.Draft = nil
	s.Check = nil
	s.Help = ""
	s.HelpAt = nil
	s.Hints = nil
	return nil
}

func (s *Stage) Suggest(submissionID, text string) error {
	if s.Status != InReview || s.Latest().ID != submissionID {
		return ErrState
	}
	text = strings.TrimSpace(text)
	if text == "" || !ValidText(text, 3000) {
		return Invalid("укажите черновик замечаний до 3000 символов")
	}
	s.FeedbackDraft = text
	return nil
}

func (t *Task) Review(s *Stage, in ReviewInput, now time.Time) error {
	if s.Status != InReview {
		return ErrState
	}
	sub := s.Latest()
	if in.Decision != Accepted && in.Decision != Changes {
		return Invalid("decision должен быть accepted или changes_requested")
	}
	if in.Minutes != nil && (*in.Minutes < 0 || *in.Minutes > 1440) {
		return Invalid("время проверки должно быть от 0 до 1440 минут")
	}
	if in.UseFeedback {
		if s.FeedbackDraft == "" {
			return Invalid("черновик замечаний отсутствует")
		}
		in.Comment = strings.TrimSpace(in.Comment + "\n" + s.FeedbackDraft)
	}
	in.Comment = strings.TrimSpace(in.Comment)
	if !ValidText(in.Comment, 6000) || (in.Decision == Changes && in.Comment == "") {
		return Invalid("для доработки нужен комментарий, максимум 6000 символов")
	}
	if len(in.Findings) != len(sub.Check.Findings) {
		return Invalid("дайте оценку каждому замечанию")
	}
	for _, f := range sub.Check.Findings {
		verdict := in.Findings[f.ID]
		if verdict != "confirm" && verdict != "dismiss" {
			return Invalid("для каждого замечания укажите confirm или dismiss")
		}
		if verdict == "confirm" && in.Decision == Accepted {
			return Invalid("есть подтверждённые ошибки, верните этап на доработку с комментарием")
		}
	}
	if t.Part.ID == "shaft-2" && s.ID == "requirements" && in.Decision == Accepted {
		if t.Variant == "" {
			return Invalid("уточните исполнение у наставника перед приёмкой требований")
		}
		if normal(sub.Work.Fields["variant"]) != normal(t.Variant) {
			return Invalid("в отправленной работе указано другое исполнение, верните этап на доработку")
		}
	}
	sub.Review = &Review{ReviewInput: in, Author: t.Mentor.Login, AssignedMentor: t.Mentor.Login, ReviewedAt: now}
	s.FeedbackDraft = ""
	s.Status = in.Decision
	if in.Decision == Changes {
		work := sub.Work
		s.Draft = &work
		return nil
	}
	next := t.Current()
	if next == nil {
		t.CompletedAt = &now
	} else {
		next.Status = Working
	}
	return nil
}

func (s *Stage) AddComment(user User, text string, now time.Time) error {
	text = strings.TrimSpace(text)
	if s.Status == Locked {
		return ErrState
	}
	if text == "" || !ValidText(text, 3000) {
		return Invalid("укажите текст комментария до 3000 символов")
	}
	s.Comments = append(s.Comments, Comment{Author: user.Login, Text: text, CreatedAt: now})
	if s.Editable() && user.Role == Mentor {
		s.Check = nil
	}
	return nil
}

func (s *Stage) SetHelp(text string) error {
	if !s.Editable() {
		return ErrState
	}
	if !ValidText(text, 800) {
		return Invalid("опишите затруднение в пределах 800 символов")
	}
	text = strings.TrimSpace(text)
	if s.Help != text {
		s.HelpAt = nil
		if text != "" {
			at := time.Now().UTC()
			s.HelpAt = &at
		}
	}
	s.Help = text
	return nil
}
