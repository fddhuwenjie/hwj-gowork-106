package domain

import "time"

// 融冰设备类型。
const (
	DeviceDC = "dc"
	DeviceAC = "ac"
)

// Device 融冰设备。
type Device struct {
	ID           int64     `json:"id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	DeviceType   string    `json:"device_type"`
	VoltageLevel string    `json:"voltage_level"`
	MaxLengthKM  float64   `json:"max_length_km"`
	MaxSections  int       `json:"max_sections"`
	Status       string    `json:"status"`
	Version      int64     `json:"version"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Validate 校验设备建档入参。
func (d *Device) Validate() error {
	if d.Code == "" {
		return Validation("设备编码 code 不能为空")
	}
	if d.Name == "" {
		return Validation("设备名称 name 不能为空")
	}
	if d.DeviceType != DeviceDC && d.DeviceType != DeviceAC {
		return Validation("设备类型 device_type 必须为 dc 或 ac")
	}
	if d.VoltageLevel == "" {
		return Validation("设备电压等级不能为空")
	}
	if d.MaxLengthKM <= 0 {
		return Validation("设备最大融冰长度必须大于 0")
	}
	if d.MaxSections <= 0 {
		return Validation("设备最大区段数必须大于 0")
	}
	return nil
}

// CheckCovers 校核设备能力是否覆盖目标线路与区段。
func CheckCovers(d *Device, line *Line, sections []Section) error {
	if d.Status != StatusActive {
		return Newf(CodeCapabilityInsufficient, "融冰设备 %s 已停用", d.Code)
	}
	if d.VoltageLevel != line.VoltageLevel {
		return Newf(CodeCapabilityInsufficient,
			"设备电压等级 %s 与线路电压等级 %s 不一致", d.VoltageLevel, line.VoltageLevel)
	}
	var total float64
	for _, s := range sections {
		total += s.LengthKM
	}
	if total > d.MaxLengthKM {
		return Newf(CodeCapabilityInsufficient,
			"目标区段总长 %.2fkm 超出设备能力 %.2fkm", total, d.MaxLengthKM).
			WithDetail("total_length_km", total).
			WithDetail("max_length_km", d.MaxLengthKM)
	}
	if len(sections) > d.MaxSections {
		return Newf(CodeCapabilityInsufficient,
			"目标区段数 %d 超出设备能力 %d", len(sections), d.MaxSections)
	}
	return nil
}
