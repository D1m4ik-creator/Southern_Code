package api

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

func TestCompareSubmittedVersionsIncludesRemovedFieldsAndReviews(t *testing.T) {
	stage := &mentor.Stage{
		Draft:         &mentor.Work{Fields: map[string]string{"secret": "private draft"}},
		FeedbackDraft: "private feedback",
		Submissions: []mentor.Submission{
			{ID: "one", Work: mentor.Work{Fields: map[string]string{"removed": "", "changed": "old", "same": "yes"}, Attachments: []string{"old", "same"}}, Review: &mentor.Review{ReviewInput: mentor.ReviewInput{Decision: mentor.Changes, Comment: "Исправить"}}},
			{ID: "two", Work: mentor.Work{Fields: map[string]string{"added": "", "changed": "new", "same": "yes"}, Attachments: []string{"new", "same"}}},
		},
	}
	got, err := compareSubmittedVersions("task", stage, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.From.Number != 1 || got.To.Number != 2 || len(got.FieldChanges) != 3 {
		t.Fatalf("unexpected comparison: %+v", got)
	}
	added, changed, removed := got.FieldChanges[0], got.FieldChanges[1], got.FieldChanges[2]
	if added.Field != "added" || added.Before != nil || added.After == nil || *added.After != "" ||
		changed.Field != "changed" || *changed.Before != "old" || *changed.After != "new" ||
		removed.Field != "removed" || removed.Before == nil || *removed.Before != "" || removed.After != nil {
		t.Fatalf("field presence or values lost: %+v", got.FieldChanges)
	}
	if len(got.Added) != 1 || got.Added[0] != "new" || len(got.Removed) != 1 || got.Removed[0] != "old" {
		t.Fatalf("attachments: %+v", got)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "private") || !strings.Contains(string(data), "Исправить") {
		t.Fatalf("comparison must include published review and exclude drafts: %s", data)
	}
}

func TestCompareSubmittedVersionsValidatesNumbersAndComparesNonAdjacent(t *testing.T) {
	stage := &mentor.Stage{Submissions: []mentor.Submission{
		{ID: "one", Work: mentor.Work{Fields: map[string]string{"value": "a"}}},
		{ID: "two", Work: mentor.Work{Fields: map[string]string{"value": "b"}}},
		{ID: "three", Work: mentor.Work{Fields: map[string]string{"value": "a"}}},
	}}
	for _, pair := range [][2]int{{0, 2}, {-1, 2}, {1, 4}, {2, 2}, {3, 1}} {
		_, err := compareSubmittedVersions("task", stage, &pair[0], &pair[1])
		if !errors.Is(err, mentor.ErrInvalid) {
			t.Fatalf("%v: got %v", pair, err)
		}
	}
	first, last := 1, 3
	to := 2
	if got, err := compareSubmittedVersions("task", stage, nil, &to); err != nil || got.From.Number != 1 || got.To.Number != 2 {
		t.Fatal("omitted from should select the submission immediately before to")
	}
	got, err := compareSubmittedVersions("task", stage, &first, &last)
	if err != nil || len(got.FieldChanges) != 0 || got.From.Submission.ID != "one" || got.To.Submission.ID != "three" {
		t.Fatalf("must compare selected versions directly: %+v %v", got, err)
	}
	for count := 0; count < 2; count++ {
		_, err := compareSubmittedVersions("task", &mentor.Stage{Submissions: stage.Submissions[:count]}, nil, nil)
		if !errors.Is(err, mentor.ErrInvalid) {
			t.Fatalf("%d submissions: got %v", count, err)
		}
	}
}
