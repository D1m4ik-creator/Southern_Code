package api

import (
	"context"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/workflow"
)

// Repository is the persistence required by the HTTP and MCP adapters.
type Repository interface {
	TaskVersions(context.Context, string, string, int64, int) ([]mentor.TaskVersion, error)
	TaskVersion(context.Context, string, string, int64) (mentor.TaskVersion, error)
	DocumentHistory(context.Context, string, string) ([]mentor.Document, error)
	RestoreTask(context.Context, mentor.User, string, int64, int64, string) (*mentor.Task, error)
	NotificationSummary(context.Context, string) (int64, int64, error)
	workflow.Tasks
	Notifications(context.Context, string, int64, int64) ([]mentor.Notification, error)
	NotificationsAfter(context.Context, string, int64, int64) ([]mentor.Notification, error)
	GenerateOverdue(context.Context) error
	ReadNotification(context.Context, string, int64) error
	Accounts(context.Context) ([]mentor.Account, error)
	AddAccount(context.Context, mentor.Account, string) error
	EditAccount(context.Context, string, *string, *string) (mentor.Account, error)
	AssignMentor(context.Context, string, string) (mentor.Account, error)
	Ping(context.Context) error
	Authenticate(context.Context, string, string) (mentor.User, error)
	CreateSession(context.Context, workflow.Session, string) error
	SessionUser(context.Context, string, string) (mentor.User, error)
	RotateSession(context.Context, string, string, string, string) (mentor.User, error)
	Sessions(context.Context, string) ([]workflow.Session, error)
	RevokeSession(context.Context, string, string) error
	RevokeAllSessions(context.Context, string) error
	RotateMCPToken(context.Context, string, time.Time) (string, error)
	RevokeMCPToken(context.Context, string) error
	MCPUser(context.Context, string) (mentor.User, error)
	CreateTrainee(context.Context, string, mentor.User, string) error
	Trainees(context.Context, string) ([]mentor.User, error)
	Trainee(context.Context, string, string) (mentor.User, error)
	LearningTasks(context.Context, string, string) ([]mentor.Task, error)
	Plan(context.Context, string) (mentor.Plan, error)
	SavePlan(context.Context, string, string, mentor.Plan) error
	Knowledge(context.Context, string, string) ([]mentor.KnowledgeArticle, error)
	KnowledgeArticle(context.Context, string, string) (mentor.KnowledgeArticle, error)
	CreateKnowledge(context.Context, string, mentor.KnowledgeArticle) error
	UpdateKnowledge(context.Context, string, mentor.KnowledgeArticle) error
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
	ChatMemory(context.Context, *mentor.Task, string, string) ([]mentor.Turn, error)
	SaveTurn(context.Context, *mentor.Task, string, string, *mentor.Turn) error
}
