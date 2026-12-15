package mentor

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func assignment(t *testing.T, templateID string) *Task {
	t.Helper()
	for _, tpl := range Builtins() {
		if tpl.ID == templateID {
			task, err := NewTask("Проверка", "", tpl, User{Login: "m", Role: Mentor}, User{Login: "t", Role: Trainee}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			return task
		}
	}
	t.Fatal("template not found")
	return nil
}

func checked(t *testing.T, task *Task, fields map[string]string) *Stage {
	t.Helper()
	step := task.Current()
	if err := task.SaveDraft(step, Work{Fields: fields}); err != nil {
		t.Fatal(err)
	}
	if err := step.CanCheck(); err != nil {
		t.Fatal(err)
	}
	c := Rules(task, step, time.Now())
	step.Check = &c
	return step
}

func ratings(c Check) map[string]string {
	decisions := map[string]string{}
	for _, f := range c.Findings {
		decisions[f.ID] = "confirm"
	}
	return decisions
}

func TestRevisionAndGate(t *testing.T) {
	task := assignment(t, "shaft-1")
	if err := task.SaveDraft(&task.Stages[2], Work{}); !errors.Is(err, ErrState) {
		t.Error("early submission was allowed")
	}
	step := checked(t, task, map[string]string{"material": "Ст3"})
	if err := task.SaveDraft(step, Work{Fields: map[string]string{"material": "Ст20"}}); err != nil {
		t.Fatal(err)
	}
	if err := step.Submit(time.Now()); !errors.Is(err, ErrState) {
		t.Fatal("old check was reused after edit")
	}
	step = checked(t, task, map[string]string{"material": "Ст3"})
	if err := step.Submit(time.Now()); err != nil {
		t.Fatal(err)
	}
	sub := step.Latest()
	if err := step.Suggest("obsolete", "не публиковать"); !errors.Is(err, ErrState) {
		t.Error("wrong submission")
	}
	if err := step.Suggest(sub.ID, "Сверьте материал."); err != nil {
		t.Fatal(err)
	}
	if task.For(task.Trainee).Stages[0].FeedbackDraft != "" || task.For(task.Mentor).Stages[0].FeedbackDraft == "" {
		t.Error("private feedback visibility")
	}
	if strings.Contains(task.Export(), "Сверьте материал.") {
		t.Fatal("draft included in export")
	}
	if err := task.Review(step, ReviewInput{Decision: Changes, Comment: "исправить"}, time.Now()); !errors.Is(err, ErrInvalid) {
		t.Error("missing verdicts")
	}
	review := ReviewInput{Decision: Changes, Findings: ratings(sub.Check)}
	if err := task.Review(step, ReviewInput{Decision: Accepted, Findings: review.Findings, Comment: "Принято"}, time.Now()); !errors.Is(err, ErrInvalid) || step.Status != InReview {
		t.Fatal("confirmed errors must prevent acceptance even with a comment")
	}
	if err := task.Review(step, review, time.Now()); !errors.Is(err, ErrInvalid) {
		t.Error("missing comment")
	}
	review.UseFeedback = true
	if err := task.Review(step, review, time.Now()); err != nil {
		t.Fatal(err)
	}
	if step.Latest().Review.Comment != "Сверьте материал." || step.FeedbackDraft != "" {
		t.Error("suggestion was not published exactly once")
	}
	if err := step.Submit(time.Now()); !errors.Is(err, ErrState) {
		t.Fatal("returned revision reused its check")
	}
	step = checked(t, task, map[string]string{
		"variant": "00", "material": "Сталь 38Х2МЮА", "standard": "ГОСТ 4543-71", "hardness": "25–30 HRC",
		"depth": "h > 0,35 мм", "hv": "HV > 850", "contact": "80%", "surfaces": "Ø45 h8, 8 сфер Ø23,5H6",
	})
	if len(step.Check.Findings) != 0 {
		t.Fatalf("false positives: %+v", step.Check.Findings)
	}
	if err := step.Submit(time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := task.Review(step, ReviewInput{Decision: Accepted}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if step.Submissions[0].Work.Fields["material"] != "Ст3" || task.Current().ID != "blank" || len(step.Submissions) != 2 {
		t.Fatal("history or sequencing broken")
	}
	if p := task.Progress(); p.Accepted != 1 || p.Returns != 1 || p.Revisions != 2 || p.TimedReviews != 0 {
		t.Fatalf("bad progress %+v", p)
	}
}

func TestVariantAndMachineConflict(t *testing.T) {
	task := assignment(t, "shaft-2")
	step := checked(t, task, map[string]string{"variant": "Вал 2-03", "depth": ">=0,35"})
	for _, field := range []string{"variant", "depth"} {
		if !slices.ContainsFunc(step.Check.Findings, func(f Finding) bool { return f.Field == field }) {
			t.Errorf("missing %s", field)
		}
	}
	if err := task.SetVariant("Вал 2-07", "изменение"); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted unknown variant")
	}
	if err := task.SetVariant("Вал 2-03", "Условие учебного примера"); err != nil || step.Check != nil {
		t.Fatalf("stale check: %v", err)
	}
	machine := &task.Stages[2]
	machine.Draft = &Work{Fields: map[string]string{"machine": "SOLEX NL635ZF", "length_mm": "900", "diameter_mm": "631"}}
	check := Rules(task, machine, time.Now())
	for _, part := range []string{"15 и 1500", "630"} {
		if !slices.ContainsFunc(check.Findings, func(f Finding) bool { return strings.Contains(f.Message, part) }) {
			t.Errorf("missing %s", part)
		}
	}
	if slices.ContainsFunc(check.Findings, func(f Finding) bool { return f.Field == "length_mm" }) {
		t.Fatal("resolved contradictory maximum without confirmation")
	}
}

func TestCastingRulesArePartSpecific(t *testing.T) {
	for _, id := range []string{"housing-1", "housing-2"} {
		task := assignment(t, id)
		fields := map[string]string{"material": "ВЧ-50", "standard": "ГОСТ 7293-85", "casting": task.Part.CastingAccuracy, "zones": "по п. 9", "axes": "≤ 0,04 мм"}
		stage := checked(t, task, fields)
		if len(stage.Check.Findings) != 0 {
			t.Error(stage.Check.Findings)
		}
		fields["casting"] = "другая отливка"
		fields["axes"] = "0,4"
		c := Rules(task, stage, time.Now())
		if len(c.Findings) != 2 {
			t.Error(c.Findings)
		}
	}
}

func TestGenericTemplate(t *testing.T) {
	task := assignment(t, "diagram")
	s := task.Current()
	if err := task.SaveDraft(s, Work{Fields: map[string]string{"result": "Набросок"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.CanCheck(); !errors.Is(err, ErrInvalid) {
		t.Error("missing required file allowed")
	}
	if err := task.SaveDraft(s, Work{Fields: map[string]string{"material": "ВЧ45"}}); !errors.Is(err, ErrInvalid) {
		t.Error("foreign field")
	}
	if err := task.SaveDraft(s, Work{Fields: map[string]string{}, Attachments: []string{"other-file"}}); !errors.Is(err, ErrInvalid) {
		t.Error("foreign attachment")
	}
}
