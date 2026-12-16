package mentor

import "time"

type TaskVersion struct {
	Version      int64     `json:"version"`
	RecordedAt   time.Time `json:"recorded_at"`
	Actor        string    `json:"actor"`
	Reason       string    `json:"reason"`
	RestoredFrom *int64    `json:"restored_from,omitempty"`
	Accepted     int       `json:"accepted"`
	Total        int       `json:"total"`
	Documents    int       `json:"documents"`
	Task         *Task     `json:"task,omitempty"`
}
