package domain

import "time"

// Batch 融冰批次，封存拓扑/覆冰/规则/设备快照。
type Batch struct {
	ID               int64      `json:"id"`
	BatchNo          string     `json:"batch_no"`
	TicketID         int64      `json:"ticket_id"`
	LineID           int64      `json:"line_id"`
	CircuitID        int64      `json:"circuit_id"`
	RuleVersionID    int64      `json:"rule_version_id"`
	DeviceSnapshot   string     `json:"device_snapshot"`
	TopologySnapshot string     `json:"topology_snapshot"`
	IcingSnapshot    string     `json:"icing_snapshot"`
	Status           string     `json:"status"`
	Version          int64      `json:"version"`
	IdemKey          string     `json:"idempotency_key,omitempty"`
	SectionIDs       []int64    `json:"section_ids,omitempty"`
	SealedAt         *time.Time `json:"sealed_at,omitempty"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// TopologySnapshotData 批次封存时的拓扑快照。
type TopologySnapshotData struct {
	Line     Line      `json:"line"`
	Circuit  Circuit   `json:"circuit"`
	Sections []Section `json:"sections"`
	FrozenAt time.Time `json:"frozen_at"`
}

// IcingPoint 单个区段封存时刻的覆冰状态。
type IcingPoint struct {
	ObservationID int64     `json:"observation_id"`
	ThicknessMM   float64   `json:"thickness_mm"`
	Level         string    `json:"level"`
	ObservedAt    time.Time `json:"observed_at"`
}
