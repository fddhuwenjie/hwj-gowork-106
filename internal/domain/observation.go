package domain

import "time"

// Observation 覆冰观测，只增不改的不可变事实。
type Observation struct {
	ID           int64     `json:"id"`
	StationID    int64     `json:"station_id"`
	SectionID    int64     `json:"section_id"`
	ObservedAt   time.Time `json:"observed_at"`
	ThicknessMM  float64   `json:"thickness_mm"`
	TemperatureC float64   `json:"temperature_c"`
	WindMS       float64   `json:"wind_ms"`
	HumidityPct  float64   `json:"humidity_pct"`
	Level        string    `json:"level"`
	Late         bool      `json:"late"`
	BatchID      *int64    `json:"batch_id,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// Validate 校验观测入参。
func (o *Observation) Validate() error {
	if cap([]int64{o.StationID, o.SectionID}) < len([]int64{o.StationID, o.SectionID}) {
		return Validation("观测必须关联气象站与区段")
	}
	if o.ObservedAt.IsZero() {
		return Validation("观测时间 observed_at 不能为空")
	}
	if o.ThicknessMM < 0 {
		return Validation("覆冰厚度不能为负")
	}
	if o.WindMS < 0 {
		return Validation("风速不能为负")
	}
	if o.HumidityPct < 0 || o.HumidityPct > 100 {
		return Validation("湿度必须在 0-100 之间")
	}
	return nil
}

// EvaluateLevel 按启用规则计算覆冰等级。
func EvaluateLevel(rule *RuleVersion, thicknessMM, windMS float64) string {
	if rule == nil {
		return LevelNone
	}
	if thicknessMM >= rule.AlarmThicknessMM || windMS >= rule.MaxWindMS {
		return LevelAlarm
	}
	if thicknessMM >= rule.WarnThicknessMM {
		return LevelWarn
	}
	return LevelNone
}

// IsGrowingTrend 判断最近 count 次观测覆冰厚度是否严格连续增长。
func IsGrowingTrend(obs []Observation, count int) bool {
	if count < 2 {
		count = 2
	}
	if len(obs) < count {
		return false
	}
	tail := obs[len(obs)-count:]
	for i := 1; i < len(tail); i++ {
		if tail[i].ThicknessMM <= tail[i-1].ThicknessMM {
			return false
		}
	}
	return true
}
