package domain

import "time"

// RuleVersion 风险规则版本，全库同一时刻仅一个启用。
type RuleVersion struct {
	ID               int64      `json:"id"`
	VersionNo        string     `json:"version_no"`
	WarnThicknessMM  float64    `json:"warn_thickness_mm"`
	AlarmThicknessMM float64    `json:"alarm_thickness_mm"`
	GrowthRateMMPerH float64    `json:"growth_rate_mm_per_h"`
	MaxWindMS        float64    `json:"max_wind_ms"`
	SafeThicknessMM  float64    `json:"safe_thickness_mm"`
	Status           string     `json:"status"`
	CreatedBy        string     `json:"created_by"`
	EnabledAt        *time.Time `json:"enabled_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

// Validate 校验规则版本入参。
func (r *RuleVersion) Validate() error {
	if r.VersionNo == "" {
		return Validation("规则版本号 version_no 不能为空")
	}
	if r.WarnThicknessMM <= 0 || r.AlarmThicknessMM <= 0 {
		return Validation("预警/告警厚度阈值必须大于 0")
	}
	if r.AlarmThicknessMM < r.WarnThicknessMM {
		return Validation("告警阈值不能低于预警阈值")
	}
	if r.SafeThicknessMM <= 0 {
		return Validation("复电安全阈值 safe_thickness_mm 必须大于 0")
	}
	if r.SafeThicknessMM > r.WarnThicknessMM {
		return Validation("复电安全阈值不能高于预警阈值")
	}
	if r.MaxWindMS <= 0 {
		return Validation("最大风速阈值必须大于 0")
	}
	return nil
}
