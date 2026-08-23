package domain

import "time"

// Measure 接地与隔离措施。
type Measure struct {
	ID             int64      `json:"id"`
	TicketID       int64      `json:"ticket_id"`
	SectionID      int64      `json:"section_id"`
	Type           string     `json:"type"`
	AppliedBy      string     `json:"applied_by"`
	AppliedAt      time.Time  `json:"applied_at"`
	EffectiveFrom  time.Time  `json:"effective_from"`
	EffectiveUntil time.Time  `json:"effective_until"`
	ConfirmedBy    string     `json:"confirmed_by,omitempty"`
	ConfirmedAt    *time.Time `json:"confirmed_at,omitempty"`
	Status         string     `json:"status"`
	Version        int64      `json:"version"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// Validate 校验措施布置入参。
func (m *Measure) Validate() error {
	if m.Type != MeasureIsolation && m.Type != MeasureGrounding {
		return Validation("措施类型 type 必须为 isolation 或 grounding")
	}
	if m.SectionID <= 0 {
		return Validation("措施必须绑定区段")
	}
	if m.AppliedBy == "" {
		return Validation("布置人 applied_by 不能为空")
	}
	if m.EffectiveFrom.IsZero() || m.EffectiveUntil.IsZero() {
		return Validation("措施有效期不能为空")
	}
	if !m.EffectiveUntil.After(m.EffectiveFrom) {
		return Validation("措施有效期 effective_until 必须晚于 effective_from")
	}
	return nil
}

// CoversWindow 措施有效期是否覆盖整个作业窗口。
func (m *Measure) CoversWindow(ws, we time.Time) bool {
	return !m.EffectiveFrom.After(ws) && !m.EffectiveUntil.Before(we)
}

// CheckMeasuresComplete 校核全部目标区段的隔离与接地措施均已确认且覆盖作业窗口。
func CheckMeasuresComplete(sections []Section, measures []Measure, ws, we time.Time) error {
	type key struct {
		section int64
		mtype   string
	}
	ok := map[key]bool{}
	for _, m := range measures {
		if m.Status == MeasureConfirmed && m.CoversWindow(ws, we) {
			ok[key{m.SectionID, m.Type}] = true
		}
	}
	for _, s := range sections {
		if !ok[key{s.ID, MeasureIsolation}] {
			return Newf(CodeMeasureIncomplete,
				"区段 %s 缺少已确认且覆盖作业窗口的停电隔离措施", s.Code)
		}
		if !ok[key{s.ID, MeasureGrounding}] {
			return Newf(CodeMeasureIncomplete,
				"区段 %s 缺少已确认且覆盖作业窗口的接地措施", s.Code)
		}
	}
	return nil
}
