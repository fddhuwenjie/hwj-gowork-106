package domain

import "time"

// Warning 覆冰预警。
type Warning struct {
	ID            int64      `json:"id"`
	RuleVersionID int64      `json:"rule_version_id"`
	SectionID     int64      `json:"section_id"`
	ObservationID int64      `json:"observation_id"`
	Level         string     `json:"level"`
	Message       string     `json:"message"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	ClosedAt      *time.Time `json:"closed_at,omitempty"`
}

// Open 预警是否未闭环。
func (w *Warning) Open() bool {
	return w.Status == WarningOpen || w.Status == WarningAcknowledged
}
