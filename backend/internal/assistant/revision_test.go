package assistant

import (
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func TestContextRespectsDocumentRevisions(t *testing.T) {
	task := &mentor.Task{Documents: []mentor.Document{{ID: "a", Excerpt: "old"}, {ID: "b", Supersedes: "a", Excerpt: "current"}}}
	for _, id := range []string{"", "a"} {
		ctx, err := (Engine{}).contextFor(task, &mentor.Stage{}, id, "")
		if err != nil {
			t.Fatal(err)
		}
		if id == "" && (len(ctx.Sources) != 1 || ctx.Sources[0].Text != "current") {
			t.Fatal(ctx.Sources)
		}
		if id == "a" && ctx.Sources[0].Text != "old" {
			t.Fatal(ctx.Sources)
		}
	}
}
