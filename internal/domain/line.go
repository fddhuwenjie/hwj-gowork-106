package domain

import "time"

// Line 输电线路。
type Line struct {
	ID           int64     `json:"id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	VoltageLevel string    `json:"voltage_level"`
	Region       string    `json:"region"`
	Status       string    `json:"status"`
	Version      int64     `json:"version"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Validate 校验线路建档入参。
func (l *Line) Validate() error {
	if l.Code == "" {
		return Validation("线路编码 code 不能为空")
	}
	if l.Name == "" {
		return Validation("线路名称 name 不能为空")
	}
	if l.VoltageLevel == "" {
		return Validation("电压等级 voltage_level 不能为空")
	}
	return nil
}

// Active 线路是否可用。
func (l *Line) Active() bool { return l.Status == StatusActive }
