package domain

import "time"

// Permit 调度许可，复电放行凭证。
type Permit struct {
	ID           int64     `json:"id"`
	PermitNo     string    `json:"permit_no"`
	BatchID      int64     `json:"batch_id"`
	TicketID     int64     `json:"ticket_id"`
	IssuedBy     string    `json:"issued_by"`
	IssuedAt     time.Time `json:"issued_at"`
	ExpiresAt    time.Time `json:"expires_at"`
	Status       string    `json:"status"`
	Version      int64     `json:"version"`
	IdemKey      string    `json:"idempotency_key,omitempty"`
	RevokeReason string    `json:"revoke_reason,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Effective 许可当前是否有效（已签发且未到期）。
func (p *Permit) Effective(now time.Time) bool {
	return p.Status == PermitIssued && now.Before(p.ExpiresAt)
}
