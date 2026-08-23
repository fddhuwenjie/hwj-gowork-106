package domain

import "time"

// Ticket 作业票，承载融冰窗口申报与审批。
type Ticket struct {
	ID          int64     `json:"id"`
	TicketNo    string    `json:"ticket_no"`
	LineID      int64     `json:"line_id"`
	CircuitID   int64     `json:"circuit_id"`
	DeviceID    int64     `json:"device_id"`
	Applicant   string    `json:"applicant"`
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
	Status      string    `json:"status"`
	Version     int64     `json:"version"`
	IdemKey     string    `json:"idempotency_key,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Validate 校验作业票申报入参。
func (t *Ticket) Validate() error {
	if t.TicketNo == "" {
		return Validation("作业票号 ticket_no 不能为空")
	}
	if t.LineID <= 0 || t.CircuitID <= 0 {
		return Validation("作业票必须关联线路与回路")
	}
	if t.DeviceID <= 0 {
		return Validation("作业票必须指定融冰设备")
	}
	if t.Applicant == "" {
		return Validation("申请人 applicant 不能为空")
	}
	if t.WindowStart.IsZero() || t.WindowEnd.IsZero() {
		return Validation("作业窗口不能为空")
	}
	if !t.WindowEnd.After(t.WindowStart) {
		return Validation("作业窗口 window_end 必须晚于 window_start")
	}
	return nil
}

// WindowsOverlap 判断两个左闭右开窗口 [s,e) 是否重叠。
func WindowsOverlap(s1, e1, s2, e2 time.Time) bool {
	return s1.Before(e2) && s2.Before(e1)
}

// Overlaps 判断本票窗口与另一票是否重叠。
func (t *Ticket) Overlaps(o *Ticket) bool {
	return WindowsOverlap(t.WindowStart, t.WindowEnd, o.WindowStart, o.WindowEnd)
}

// WindowActive 判断当前时刻是否处于作业窗口内。
func (t *Ticket) WindowActive(now time.Time) bool {
	return !now.Before(t.WindowStart) && now.Before(t.WindowEnd)
}
