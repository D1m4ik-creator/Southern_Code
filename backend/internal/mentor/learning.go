package mentor

import (
	"slices"
	"strings"
)

// Plan stores mentor priorities. New assignments follow in creation order.
type Plan struct {
	Version int64    `json:"version"`
	Goal    string   `json:"goal"`
	TaskIDs []string `json:"task_ids"`
}

type Path struct {
	Plan       Plan       `json:"plan"`
	Tasks      []Progress `json:"tasks"`
	NextTaskID string     `json:"next_task_id,omitempty"`
}

func (p Plan) Prepare(tasks []Task) (Path, error) {
	p.Goal = strings.TrimSpace(p.Goal)
	if p.Version < 0 || p.Goal == "" || !ValidText(p.Goal, 1000) || p.TaskIDs == nil {
		return Path{}, Invalid("укажите цель до 1000 символов и массив task_ids")
	}
	return p.Order(tasks)
}

func (p Plan) Order(tasks []Task) (Path, error) {
	pending := make(map[string]Progress, len(tasks))
	for i := range tasks {
		pending[tasks[i].ID] = tasks[i].Progress()
	}
	path := Path{Plan: p, Tasks: make([]Progress, 0, len(tasks))}
	appendTask := func(progress Progress) {
		path.Tasks = append(path.Tasks, progress)
		if path.NextTaskID == "" && (progress.Status == Working || progress.Status == Changes) {
			path.NextTaskID = progress.ID
		}
		delete(pending, progress.ID)
	}
	for _, id := range p.TaskIDs {
		progress, ok := pending[id]
		if !ok {
			return Path{}, Invalid("в плане есть повтор или недоступное задание")
		}
		appendTask(progress)
	}
	for _, task := range tasks {
		if progress, ok := pending[task.ID]; ok {
			appendTask(progress)
		}
	}
	return path, nil
}

type WorkVersion struct {
	Number        int        `json:"number"`
	Submission    Submission `json:"submission"`
	ChangedFields []string   `json:"changed_fields"`
	Added         []string   `json:"added_attachments"`
	Removed       []string   `json:"removed_attachments"`
}

func (s Stage) Versions() []WorkVersion {
	result := make([]WorkVersion, 0, len(s.Submissions))
	var previous Work
	for i, sub := range s.Submissions {
		v := WorkVersion{Number: i + 1, Submission: sub, ChangedFields: []string{}, Added: []string{}, Removed: []string{}}
		for key, value := range sub.Work.Fields {
			if old, ok := previous.Fields[key]; !ok || old != value {
				v.ChangedFields = append(v.ChangedFields, key)
			}
		}
		for key := range previous.Fields {
			if _, ok := sub.Work.Fields[key]; !ok {
				v.ChangedFields = append(v.ChangedFields, key)
			}
		}
		slices.Sort(v.ChangedFields)
		for _, id := range sub.Work.Attachments {
			if !slices.Contains(previous.Attachments, id) {
				v.Added = append(v.Added, id)
			}
		}
		for _, id := range previous.Attachments {
			if !slices.Contains(sub.Work.Attachments, id) {
				v.Removed = append(v.Removed, id)
			}
		}
		result = append(result, v)
		previous = sub.Work
	}
	return result
}
