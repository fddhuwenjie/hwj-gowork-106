package domain

import "time"

// Reading 巡检读数，只增不改。
type Reading struct {
	ID          int64     `json:"id"`
	BatchID     int64     `json:"batch_id"`
	SectionID   int64     `json:"section_id"`
	Seq         int       `json:"seq"`
	MeasuredAt  time.Time `json:"measured_at"`
	ThicknessMM float64   `json:"thickness_mm"`
	MeasuredBy  string    `json:"measured_by"`
	CreatedAt   time.Time `json:"created_at"`
}

// Validate 校验读数入参。
func (r *Reading) Validate() error {
	if r.SectionID <= 0 {
		return Validation("读数必须关联区段")
	}
	if r.MeasuredAt.IsZero() {
		return Validation("复测时间 measured_at 不能为空")
	}
	if r.ThicknessMM < 0 {
		return Validation("复测厚度不能为负")
	}
	if r.MeasuredBy == "" {
		return Validation("复测人 measured_by 不能为空")
	}
	return nil
}

// CheckReadingOrder 校验读数时间顺序：同批次内读数时间单调不减。
func CheckReadingOrder(last *Reading, measuredAt time.Time) error {
	if last != nil && measuredAt.Before(last.MeasuredAt) {
		return Newf(CodeRuleViolation,
			"巡检读数时间必须按时间顺序递增：本次 %s 早于上次 %s",
			measuredAt.Format(time.RFC3339), last.MeasuredAt.Format(time.RFC3339))
	}
	return nil
}

// MissingSections 计算快照区段中尚无读数的区段清单。
func MissingSections(sectionIDs []int64, readings []Reading) []int64 {
	done := map[int64]bool{}
	for _, r := range readings {
		done[r.SectionID] = true
	}
	var missing []int64
	for _, id := range sectionIDs {
		if !done[id] {
			missing = append(missing, id)
		}
	}
	return missing
}

// UnqualifiedSections 计算各区段最新读数仍高于安全阈值的区段清单。
func UnqualifiedSections(readings []Reading, safeMM float64) []int64 {
	latest := map[int64]Reading{}
	for _, r := range readings {
		cur, ok := latest[r.SectionID]
		if !ok || r.MeasuredAt.After(cur.MeasuredAt) ||
			(r.MeasuredAt.Equal(cur.MeasuredAt) && r.Seq > cur.Seq) {
			latest[r.SectionID] = r
		}
	}
	var bad []int64
	for sectionID, r := range latest {
		if r.ThicknessMM > safeMM {
			bad = append(bad, sectionID)
		}
	}
	return bad
}
