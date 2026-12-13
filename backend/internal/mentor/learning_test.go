package mentor

import (
	"slices"
	"testing"
)

func TestVersionsShowRemovedFieldsAndAttachmentChanges(t *testing.T) {
	stage := Stage{
		Draft: &Work{Fields: map[string]string{"private": "not submitted"}},
		Submissions: []Submission{
			{Work: Work{Fields: map[string]string{"a": "same", "b": "old", "c": "removed"}, Attachments: []string{"one", "two"}}},
			{Work: Work{Fields: map[string]string{"a": "same", "b": "new", "d": ""}, Attachments: []string{"two", "three"}}},
		},
	}
	versions := stage.Versions()
	if len(versions) != 2 || !slices.Equal(versions[0].Added, []string{"one", "two"}) || !slices.Equal(versions[1].ChangedFields, []string{"b", "c", "d"}) || !slices.Equal(versions[1].Added, []string{"three"}) || !slices.Equal(versions[1].Removed, []string{"one"}) {
		t.Fatalf("unexpected changes: %+v", versions)
	}
}

func TestPlanKeepsNewAssignmentsAndSkipsClosedWork(t *testing.T) {
	tasks := []Task{
		{ID: "first", Stages: []Stage{{Status: Accepted}}},
		{ID: "second", Stages: []Stage{{Status: Changes}}},
		{ID: "later", Stages: []Stage{{Status: Working}}},
	}
	plan := Plan{Goal: "Повторить этап", TaskIDs: []string{"first", "second"}}
	path, err := plan.Prepare(tasks)
	if err != nil || len(path.Tasks) != 3 || path.Tasks[2].ID != "later" || path.NextTaskID != "second" {
		t.Fatalf("path %+v: %v", path, err)
	}
	for _, p := range []Plan{{Goal: "  ", TaskIDs: []string{}}, {Goal: "Цель"}, {Version: -1, Goal: "Цель", TaskIDs: []string{}}} {
		if _, err := p.Prepare(tasks); err == nil {
			t.Fatalf("invalid plan accepted: %+v", p)
		}
	}
}
