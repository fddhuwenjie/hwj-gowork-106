package domain

import "time"

// JobRun 后台作业运行记录，支持失败重试与重启恢复。
type JobRun struct {
	ID          int64     `json:"id"`
	JobName     string    `json:"job_name"`
	Kind        string    `json:"kind"`
	Payload     string    `json:"payload"`
	Status      string    `json:"status"`
	Attempts    int       `json:"attempts"`
	MaxAttempts int       `json:"max_attempts"`
	NextRetryAt time.Time `json:"next_retry_at"`
	LastError   string    `json:"last_error,omitempty"`
	DedupeKey   string    `json:"dedupe_key,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
