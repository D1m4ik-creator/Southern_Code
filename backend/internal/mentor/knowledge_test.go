package mentor

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func knowledgeInput() KnowledgeInput {
	return KnowledgeInput{Title: "Проверка допуска", Content: "Сверьте допуск по чертежу.", Sources: []KnowledgeSource{
		{Title: "Чертёж детали", Reference: "Лист 2, технические требования, пункт 4", URL: "https://example.org/drawing"},
	}}
}

func TestKnowledgeRequiresLocatedSources(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*KnowledgeInput)
	}{
		{"missing sources", func(in *KnowledgeInput) { in.Sources = nil }},
		{"missing source name", func(in *KnowledgeInput) { in.Sources[0].Title = " " }},
		{"missing location", func(in *KnowledgeInput) { in.Sources[0].Reference = " " }},
		{"unsafe URL", func(in *KnowledgeInput) { in.Sources[0].URL = "javascript:alert(1)" }},
		{"credentials in URL", func(in *KnowledgeInput) { in.Sources[0].URL = "https://user:password@example.org" }},
		{"blank content", func(in *KnowledgeInput) { in.Content = "\n" }},
		{"oversized content", func(in *KnowledgeInput) { in.Content = strings.Repeat("я", 20001) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := knowledgeInput()
			tc.edit(&in)
			if err := in.Validate(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("expected invalid input, got %v", err)
			}
		})
	}
	valid := knowledgeInput()
	valid.Sources[0].URL = ""
	if err := valid.Validate(); err != nil {
		t.Fatalf("a local source does not require a URL: %v", err)
	}
}

func TestKnowledgeOwnershipAndRevision(t *testing.T) {
	u := User{Login: "mentor", Role: Mentor}
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	in := knowledgeInput()
	if _, err := NewKnowledgeArticle(in, User{Login: "trainee", Role: Trainee}, at); !errors.Is(err, ErrForbidden) {
		t.Fatalf("trainee created an article: %v", err)
	}
	a, err := NewKnowledgeArticle(in, u, at)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == "" || a.Mentor != u.Login || a.Version != 1 || !a.CreatedAt.Equal(at) {
		t.Fatalf("incorrect initial article: %+v", a)
	}
	for _, actor := range []User{{Login: "another", Role: Mentor}, {Login: "mentor", Role: Trainee}} {
		if err := a.Update(in, actor, 1, at); !errors.Is(err, ErrForbidden) {
			t.Fatalf("unauthorized edit: %v", err)
		}
	}
	if err := a.Update(in, u, 0, at); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale edit accepted: %v", err)
	}
	invalid := knowledgeInput()
	invalid.Sources = nil
	if err := a.Update(invalid, u, 1, at); !errors.Is(err, ErrInvalid) || a.Version != 1 {
		t.Fatalf("invalid edit mutated article: %v, %+v", err, a)
	}
	in.Content = "Уточнённая инструкция"
	updated := at.Add(time.Hour)
	if err := a.Update(in, u, 1, updated); err != nil {
		t.Fatal(err)
	}
	if a.Version != 2 || a.Content != in.Content || !a.CreatedAt.Equal(at) || !a.UpdatedAt.Equal(updated) {
		t.Fatalf("incorrect update: %+v", a)
	}
	if err := a.Update(in, u, 1, updated); !errors.Is(err, ErrConflict) {
		t.Fatalf("repeated edit accepted: %v", err)
	}
}
