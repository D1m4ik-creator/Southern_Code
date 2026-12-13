package api

import (
	"context"
	"net/http"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

type learningProfile struct {
	Path mentor.Path `json:"path"`
	mentor.LearningInsights
}

func (srv *server) learning(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	profile, err := srv.learningProfile(r.Context(), u, r.PathValue("login"))
	if err != nil {
		return err
	}
	respond(w, 200, profile)
	return nil
}

func (srv *server) learningProfile(ctx context.Context, u mentor.User, login string) (learningProfile, error) {
	trainee := u
	if u.Role == mentor.Mentor {
		var err error
		trainee, err = srv.Store.Trainee(ctx, u.Login, login)
		if err != nil {
			return learningProfile{}, err
		}
	} else if u.Login != login {
		return learningProfile{}, mentor.ErrNotFound
	}
	plan, err := srv.Store.Plan(ctx, login)
	if err != nil {
		return learningProfile{}, err
	}
	tasks, err := srv.Store.LearningTasks(ctx, u.Login, login)
	if err != nil {
		return learningProfile{}, err
	}
	path, err := plan.Order(tasks)
	if err != nil {
		return learningProfile{}, err
	}
	insights := mentor.TraineeLearning(tasks, login)
	insights.Trainee = trainee
	return learningProfile{Path: path, LearningInsights: insights}, nil
}

type planInput struct {
	Version *int64   `json:"version"`
	Goal    string   `json:"goal"`
	TaskIDs []string `json:"task_ids"`
}

func (srv *server) setPlan(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	if u.Role != mentor.Mentor {
		return mentor.ErrForbidden
	}
	var in planInput
	if err := decode(r, &in); err != nil {
		return err
	}
	path, err := srv.savePlan(r.Context(), u, r.PathValue("login"), in)
	if err != nil {
		return err
	}
	respond(w, 200, path)
	return nil
}

func (srv *server) savePlan(ctx context.Context, u mentor.User, login string, in planInput) (mentor.Path, error) {
	if u.Role != mentor.Mentor {
		return mentor.Path{}, mentor.ErrForbidden
	}
	if _, err := srv.Store.Trainee(ctx, u.Login, login); err != nil {
		return mentor.Path{}, err
	}
	if in.Version == nil {
		return mentor.Path{}, mentor.Invalid("укажите текущую версию плана")
	}
	tasks, err := srv.Store.LearningTasks(ctx, u.Login, login)
	if err != nil {
		return mentor.Path{}, err
	}
	plan := mentor.Plan{Version: *in.Version, Goal: in.Goal, TaskIDs: in.TaskIDs}
	path, err := plan.Prepare(tasks)
	if err != nil {
		return mentor.Path{}, err
	}
	if err := srv.Store.SavePlan(ctx, u.Login, login, path.Plan); err != nil {
		return mentor.Path{}, err
	}
	path.Plan.Version++
	return path, nil
}

func (srv *server) workload(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	data, err := srv.mentorWorkload(r.Context(), u)
	if err != nil {
		return err
	}
	respond(w, 200, data)
	return nil
}

func (srv *server) mentorWorkload(ctx context.Context, u mentor.User) (mentor.WorkloadAnalytics, error) {
	if u.Role != mentor.Mentor {
		return mentor.WorkloadAnalytics{}, mentor.ErrForbidden
	}
	tasks, err := srv.Store.LearningTasks(ctx, u.Login, "")
	if err != nil {
		return mentor.WorkloadAnalytics{}, err
	}
	return mentor.MentorWorkload(tasks, now()), nil
}

func (srv *server) versions(w http.ResponseWriter, r *http.Request, u mentor.User) error {
	_, stage, err := srv.stage(r, u)
	if err != nil {
		return err
	}
	respond(w, 200, stage.Versions())
	return nil
}
