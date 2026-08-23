package domain

import "time"

// Circuit 导线回路，一回导线覆盖若干区段，是窗口冲突校核单元。
type Circuit struct {
	ID         int64     `json:"id"`
	LineID     int64     `json:"line_id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	Version    int64     `json:"version"`
	SectionIDs []int64   `json:"section_ids,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Validate 校验回路建档入参。
func (c *Circuit) Validate() error {
	if c.Code == "" {
		return Validation("回路编码 code 不能为空")
	}
	if c.Name == "" {
		return Validation("回路名称 name 不能为空")
	}
	if len(c.SectionIDs) == 0 {
		return Validation("回路必须覆盖至少一个区段")
	}
	// 区段不得重复：无效拓扑输入在写入前拒绝，避免落库后产生关联冲突与部分数据。
	seen := map[int64]struct{}{}
	for _, sid := range c.SectionIDs {
		if _, ok := seen[sid]; ok {
			return Newf(CodeValidation, "回路覆盖区段 %d 重复", sid)
		}
		seen[sid] = struct{}{}
	}
	return nil
}
