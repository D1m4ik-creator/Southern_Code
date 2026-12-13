package api

import (
	"net/http"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

type learningProfile struct {
	Path mentor.Path `json:"path"`
	mentor.LearningInsights
}

func (srv *server) learning(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	login := r.PathValue("login")
	trainee := u
	if u.Role == mentor.Mentor {
		var err error
		trainee, err = srv.Store.Trainee(r.Context(), u.Login, login)
		if err != nil {
			return err
		}
	} else if u.Login != login {
		return mentor.ErrNotFound
	}
	plan, err := srv.Store.Plan(r.Context(), login)
	if err != nil {
		return err
	}
	tasks, err := srv.Store.LearningTasks(r.Context(), u.Login, login)
	if err != nil {
		return err
	}
	path, err := plan.Order(tasks)
	if err != nil {
		return err
	}
	insights := mentor.TraineeLearning(tasks, login)
	insights.Trainee = trainee
	respond(w, 200, learningProfile{Path: path, LearningInsights: insights})
	return nil
}

func (srv *server) setPlan(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	login := r.PathValue("login")
	if _, err := srv.Store.Trainee(r.Context(), u.Login, login); err != nil {
		return err
	}
	var in struct {
		Version *int64   `json:"version"`
		Goal    string   `json:"goal"`
		TaskIDs []string `json:"task_ids"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Version == nil {
		return mentor.Invalid("укажите текущую версию плана")
	}
	tasks, err := srv.Store.LearningTasks(r.Context(), u.Login, login)
	if err != nil {
		return err
	}
	plan := mentor.Plan{Version: *in.Version, Goal: in.Goal, TaskIDs: in.TaskIDs}
	path, err := plan.Prepare(tasks)
	if err != nil {
		return err
	}
	if err := srv.Store.SavePlan(r.Context(), u.Login, login, path.Plan); err != nil {
		return err
	}
	path.Plan.Version++
	respond(w, 200, path)
	return nil
}

func (srv *server) workload(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	tasks, err := srv.Store.LearningTasks(r.Context(), u.Login, "")
	if err != nil {
		return err
	}
	respond(w, 200, mentor.MentorWorkload(tasks, now()))
	return nil
}

func (srv *server) versions(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	_, stage, err := srv.stage(r, u)
	if err != nil {
		return err
	}
	respond(w, 200, stage.Versions())
	return nil
}
