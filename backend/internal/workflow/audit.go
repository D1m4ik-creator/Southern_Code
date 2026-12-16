package workflow

import "context"

type auditKey struct{}
type Audit struct{ Actor, Reason string }

func WithAudit(ctx context.Context, actor, reason string) context.Context {
	return context.WithValue(ctx, auditKey{}, Audit{actor, reason})
}
func AuditFrom(ctx context.Context) Audit { v, _ := ctx.Value(auditKey{}).(Audit); return v }
