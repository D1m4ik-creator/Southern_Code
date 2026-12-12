package api

import (
	"context"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
)

// Repository is the persistence required by the HTTP and MCP adapters.
type Repository interface {
	workflow.Tasks
	Ping(context.Context) error
	Login(context.Context, string, string) (workflow.Session, error)
	SessionUser(context.Context, string) (mentor.User, error)
	Logout(context.Context, string) error
	CreateTrainee(context.Context, string, mentor.User, string) error
	Trainees(context.Context, string) ([]mentor.User, error)
	Trainee(context.Context, string, string) (mentor.User, error)
	Contacts(context.Context, string) ([]mentor.User, error)
	Send(context.Context, string, string, string) (workflow.Message, error)
	Messages(context.Context, string, string, int64, int) ([]workflow.Message, error)
	CreateTemplate(context.Context, string, mentor.Template) error
	Templates(context.Context, string) ([]mentor.Template, error)
	Template(context.Context, string, string) (mentor.Template, error)
	Create(context.Context, *mentor.Task) error
	Progress(context.Context, string) ([]mentor.Progress, error)
	Content(context.Context, string, string) ([]byte, error)
	History(context.Context, string, string, string, int64, int) ([]mentor.Turn, error)
	SaveTurn(context.Context, *mentor.Task, string, string, *mentor.Turn) error
}
