package mentor

import "time"

type Notification struct {
	ID      int64      `json:"id"`
	Kind    string     `json:"kind"`
	TaskID  string     `json:"task_id"`
	Title   string     `json:"title"`
	StageID string     `json:"stage_id"`
	Created time.Time  `json:"created_at"`
	Read    *time.Time `json:"read_at,omitempty"`
}
