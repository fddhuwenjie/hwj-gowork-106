package domain

import "time"

// Station 气象站，绑定线路与区段上报观测。
type Station struct {
	ID        int64     `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	LineID    int64     `json:"line_id"`
	SectionID int64     `json:"section_id"`
	Status    string    `json:"status"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Validate 校验气象站建档入参。
func (s *Station) Validate() error {
	if s.Code == "" {
		return Validation("气象站编码 code 不能为空")
	}
	if s.Name == "" {
		return Validation("气象站名称 name 不能为空")
	}
	if s.LineID <= 0 || s.SectionID <= 0 {
		return Validation("气象站必须绑定线路与区段")
	}
	return nil
}
