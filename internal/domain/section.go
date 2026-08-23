package domain

import "time"

// Section 杆塔区段，线路拓扑的最小单元。
type Section struct {
	ID         int64     `json:"id"`
	LineID     int64     `json:"line_id"`
	Code       string    `json:"code"`
	SeqNo      int       `json:"seq_no"`
	StartTower string    `json:"start_tower"`
	EndTower   string    `json:"end_tower"`
	LengthKM   float64   `json:"length_km"`
	Status     string    `json:"status"`
	Version    int64     `json:"version"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Validate 校验区段建档入参。
func (s *Section) Validate() error {
	if s.Code == "" {
		return Validation("区段编码 code 不能为空")
	}
	if s.SeqNo <= 0 {
		return Validation("拓扑序号 seq_no 必须为正整数")
	}
	if s.LengthKM <= 0 {
		return Validation("区段长度 length_km 必须大于 0")
	}
	if s.StartTower == "" || s.EndTower == "" {
		return Validation("起止杆塔号不能为空")
	}
	return nil
}

// Adjacent 判断两个区段是否为同线路相邻互感区段（序号相差 1）。
func Adjacent(a, b Section) bool {
	return a.LineID == b.LineID && a.ID != b.ID && abs(a.SeqNo-b.SeqNo) == 1
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
