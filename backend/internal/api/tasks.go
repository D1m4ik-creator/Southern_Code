package api

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
)

type assignmentInput struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Trainee     string `json:"trainee"`
	Template    string `json:"template_id"`
}

func (srv *server) createTask(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	var in assignmentInput
	if err := decode(r, &in); err != nil {
		return err
	}
	t, err := srv.buildTask(r.Context(), u, in)
	if err != nil {
		return err
	}
	if err := srv.Store.Create(r.Context(), t); err != nil {
		return err
	}
	respond(w, 201, t)
	return nil
}

func (srv *server) buildTask(ctx context.Context, u mentor.User, in assignmentInput) (*mentor.Task, error) {
	if u.Role != mentor.Mentor {
		return nil, mentor.ErrForbidden
	}
	if !mentor.ValidLogin(in.Trainee) || !mentor.ValidText(in.Template, 64) {
		return nil, mentor.ErrInvalid
	}
	trainee, err := srv.Store.Trainee(ctx, u.Login, in.Trainee)
	if err != nil {
		return nil, err
	}
	tpl, err := srv.Store.Template(ctx, u.Login, in.Template)
	if err != nil {
		return nil, err
	}
	return mentor.NewTask(in.Title, in.Description, tpl, u, trainee, now())
}

func (srv *server) tasks(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	tasks, err := srv.Store.Progress(r.Context(), u.Login)
	if err != nil {
		return err
	}
	status := r.URL.Query().Get("status")
	trainee := r.URL.Query().Get("trainee")
	if !slices.Contains([]string{"", mentor.Working, mentor.InReview, mentor.Changes, mentor.Completed}, status) {
		return mentor.Invalid("неизвестный статус")
	}
	result := []mentor.Progress{}
	for _, task := range tasks {
		if (status == "" || task.Status == status) && (trainee == "" || task.Trainee.Login == trainee) {
			result = append(result, task)
		}
	}
	respond(w, 200, result)
	return nil
}

type overview struct {
	Trainees       []mentor.User     `json:"trainees,omitempty"`
	Tasks          []mentor.Progress `json:"tasks"`
	AwaitingReview int               `json:"awaiting_review"`
	NeedHelp       int               `json:"need_help"`
	Reworking      int               `json:"reworking"`
	Completed      int               `json:"completed"`
}

func (srv *server) progress(ctx context.Context, u mentor.User) (overview, error) {
	data := overview{}
	tasks, err := srv.Store.Progress(ctx, u.Login)
	if err != nil {
		return data, err
	}
	data.Tasks = tasks
	if u.Role == mentor.Mentor {
		data.Trainees, err = srv.Store.Trainees(ctx, u.Login)
		if err != nil {
			return data, err
		}
	}
	for _, p := range tasks {
		if p.Help != "" {
			data.NeedHelp++
		}
		switch p.Status {
		case mentor.InReview:
			data.AwaitingReview++
		case mentor.Changes:
			data.Reworking++
		case mentor.Completed:
			data.Completed++
		}
	}
	return data, nil
}
func (srv *server) dashboard(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	result, err := srv.progress(r.Context(), u)
	if err != nil {
		return err
	}
	respond(w, 200, result)
	return nil
}

func (srv *server) task(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	task, err := srv.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return err
	}
	respond(w, 200, task.For(u))
	return nil
}

func (srv *server) export(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	task, err := srv.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="task-`+task.ID+`.md"`)
	_, err = io.WriteString(w, task.For(u).Export())
	return err
}

type revision struct {
	Version int64 `json:"version"`
}

func (srv *server) save(w http.ResponseWriter, r *http.Request, u mentor.User, t *mentor.Task, data []byte) error {
	if err := srv.Store.Save(r.Context(), t, data); err != nil {
		return err
	}
	respond(w, 200, t.For(u))
	return nil
}

func (srv *server) variant(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	var in struct {
		revision
		Variant string `json:"variant"`
		Basis   string `json:"basis"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	t, err := srv.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return err
	}
	if err := workflow.CheckVersion(t, in.Version); err != nil {
		return err
	}
	if err := t.SetVariant(in.Variant, in.Basis); err != nil {
		return err
	}
	return srv.save(w, r, u, t, nil)
}

func (srv *server) stage(r *http.Request, u mentor.User) (*mentor.Task, *mentor.Stage, error) {
	t, err := srv.Store.Task(r.Context(), u.Login, r.PathValue("task"))
	if err != nil {
		return nil, nil, err
	}
	s, err := t.Stage(r.PathValue("stage"))
	return t, s, err
}

func (srv *server) change(w http.ResponseWriter, r *http.Request, u mentor.User, role string, body any, rev *revision, apply workflow.Change) error {
	if role != "" && u.Role != role {
		return mentor.ErrForbidden
	}
	if err := decode(r, body); err != nil {
		return err
	}
	flow := workflow.Service{Tasks: srv.Store}
	t, err := flow.EditStage(r.Context(), u, role, r.PathValue("task"), r.PathValue("stage"), rev.Version, apply)
	if err != nil {
		return err
	}
	respond(w, 200, t.For(u))
	return nil
}

func (srv *server) draft(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		revision
		mentor.Work
	}
	return srv.change(w, r, u, mentor.Trainee, &in, &in.revision, func(t *mentor.Task, s *mentor.Stage) error {
		return t.SaveDraft(s, in.Work)
	})
}

func (srv *server) check(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in revision
	return srv.change(w, r, u, mentor.Trainee, &in, &in, func(t *mentor.Task, s *mentor.Stage) error {
		if err := s.CanCheck(); err != nil {
			return err
		}
		release, err := srv.acquireModel()
		if err != nil {
			return err
		}
		defer release()
		files, err := srv.evidence(r.Context(), t, s.Draft.Attachments, true)
		if err != nil {
			return err
		}
		result, err := srv.Assistant.Check(r.Context(), t, s, files)
		if err != nil {
			return err
		}
		s.Check = &result
		return nil
	})
}

func (srv *server) submit(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in revision
	return srv.change(w, r, u, mentor.Trainee, &in, &in, func(t *mentor.Task, s *mentor.Stage) error {
		if s.Check != nil && s.Check.Mode == "rules" && srv.Assistant.Model != nil {
			return mentor.Invalid("после подключения GigaChat выполните проверку повторно")
		}
		return s.Submit(now())
	})
}

func (srv *server) review(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		revision
		mentor.ReviewInput
	}
	return srv.change(w, r, u, mentor.Mentor, &in, &in.revision, func(t *mentor.Task, s *mentor.Stage) error {
		return reviewWithTimer(t, s, in.ReviewInput, now())
	})
}

type textChange struct {
	revision
	Text string `json:"text"`
}

func (srv *server) help(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in textChange
	return srv.change(w, r, u, mentor.Trainee, &in, &in.revision, func(t *mentor.Task, s *mentor.Stage) error {
		return s.SetHelp(in.Text)
	})
}

func (srv *server) comment(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in textChange
	return srv.change(w, r, u, "", &in, &in.revision, func(t *mentor.Task, s *mentor.Stage) error {
		return s.AddComment(u, in.Text, now())
	})
}

func (srv *server) chat(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	var in struct {
		Question   string `json:"question"`
		DocumentID string `json:"document_id"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	t, s, err := srv.stage(r, u)
	if err != nil {
		return err
	}
	if s.Status == mentor.Locked {
		return mentor.ErrState
	}
	release, err := srv.acquireModel()
	if err != nil {
		return err
	}
	defer release()
	history, err := srv.Store.ChatMemory(r.Context(), t, s.ID, u.Login)
	if err != nil {
		return err
	}
	files, err := srv.evidence(r.Context(), t, []string{in.DocumentID}, false)
	if err != nil {
		return err
	}
	turn, err := srv.Assistant.Chat(r.Context(), t, s, strings.TrimSpace(in.Question), in.DocumentID, history, files)
	if err != nil {
		return err
	}
	if err := srv.Store.SaveTurn(r.Context(), t, s.ID, u.Login, &turn); err != nil {
		return err
	}
	respond(w, 201, turn)
	return nil
}

func (srv *server) chatHistory(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	t, s, err := srv.stage(r, u)
	if err != nil {
		return err
	}
	before, err := number(r, "before", 0, 1<<63-1)
	if err != nil {
		return err
	}
	limit, err := number(r, "limit", 30, 100)
	if err != nil {
		return err
	}
	turns, err := srv.Store.History(r.Context(), t.ID, s.ID, u.Login, before, int(limit))
	if err != nil {
		return err
	}
	respond(w, 200, turns)
	return nil
}
