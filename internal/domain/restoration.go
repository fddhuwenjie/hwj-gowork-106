package domain

import "time"

// Restoration 复电记录，承载复电申请与复核。
type Restoration struct {
	ID         int64      `json:"id"`
	BatchID    int64      `json:"batch_id"`
	Applicant  string     `json:"applicant"`
	Reviewer   string     `json:"reviewer,omitempty"`
	AppliedAt  time.Time  `json:"applied_at"`
	ReviewedAt *time.Time `json:"reviewed_at,omitempty"`
	Decision   string     `json:"decision,omitempty"`
	Reason     string     `json:"reason,omitempty"`
	Status     string     `json:"status"`
	ReleasedAt *time.Time `json:"released_at,omitempty"`
	Version    int64      `json:"version"`
	IdemKey    string     `json:"idempotency_key,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// CheckReviewer 四眼原则：复核人必须与申请人不同。
func (r *Restoration) CheckReviewer(reviewer string) error {
	if reviewer == "" {
		return Validation("复核人 reviewer 不能为空")
	}
	if reviewer == r.Applicant {
		return RuleViolation("复电申请人与复核人必须不同（四眼原则）")
	}
	return nil
}
