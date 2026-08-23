// Package repository 定义领域读写契约（接口），由 sqlite 包实现。
package repository

import (
	"context"
	"time"

	"icesvc/internal/audit"
	"icesvc/internal/domain"
)

// TxManager 事务管理：fn 内的仓储调用自动加入同一事务。
type TxManager interface {
	// InTx 在单个 SQLite 事务中执行 fn；fn 返回 error 或 panic 时完整回滚。
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
	// Execer 返回当前上下文的事务执行器（无事务时为库连接），供审计写入。
	Execer(ctx context.Context) audit.Execer
}

// LineRepo 输电线路仓储。
type LineRepo interface {
	Create(ctx context.Context, l *domain.Line) error
	Get(ctx context.Context, id int64) (*domain.Line, error)
	List(ctx context.Context, status string, cursor, limit int64) ([]domain.Line, error)
	SetStatus(ctx context.Context, id, version int64, status string, now time.Time) error
}

// SectionRepo 杆塔区段仓储。
type SectionRepo interface {
	Create(ctx context.Context, s *domain.Section) error
	Get(ctx context.Context, id int64) (*domain.Section, error)
	GetByIDs(ctx context.Context, ids []int64) ([]domain.Section, error)
	ListByLine(ctx context.Context, lineID, cursor, limit int64) ([]domain.Section, error)
	SetStatus(ctx context.Context, id, version int64, status string, now time.Time) error
}

// CircuitRepo 导线回路仓储。
type CircuitRepo interface {
	Create(ctx context.Context, c *domain.Circuit) error
	Get(ctx context.Context, id int64) (*domain.Circuit, error)
	ListByLine(ctx context.Context, lineID int64) ([]domain.Circuit, error)
	SectionIDs(ctx context.Context, circuitID int64) ([]int64, error)
	SectionsOfCircuit(ctx context.Context, circuitID int64) ([]domain.Section, error)
}

// StationRepo 气象站仓储。
type StationRepo interface {
	Create(ctx context.Context, s *domain.Station) error
	Get(ctx context.Context, id int64) (*domain.Station, error)
	List(ctx context.Context, lineID, cursor, limit int64) ([]domain.Station, error)
}

// RuleRepo 风险规则版本仓储。
type RuleRepo interface {
	Create(ctx context.Context, r *domain.RuleVersion) error
	Get(ctx context.Context, id int64) (*domain.RuleVersion, error)
	List(ctx context.Context, cursor, limit int64) ([]domain.RuleVersion, error)
	Enabled(ctx context.Context) (*domain.RuleVersion, error)
	DisableOthers(ctx context.Context, id int64) error
	Enable(ctx context.Context, id int64, now time.Time) error
}

// ObservationRepo 覆冰观测仓储（只增）。
type ObservationRepo interface {
	Create(ctx context.Context, o *domain.Observation) error
	ListBySection(ctx context.Context, sectionID, cursor, limit int64) ([]domain.Observation, error)
	RecentBySection(ctx context.Context, sectionID int64, limit int) ([]domain.Observation, error)
	LatestBySection(ctx context.Context, sectionID int64) (*domain.Observation, error)
	ListAfterID(ctx context.Context, afterID, limit int64) ([]domain.Observation, error)
}

// WarningRepo 覆冰预警仓储。
type WarningRepo interface {
	Create(ctx context.Context, w *domain.Warning) error
	Get(ctx context.Context, id int64) (*domain.Warning, error)
	List(ctx context.Context, status string, sectionID, cursor, limit int64) ([]domain.Warning, error)
	SetStatus(ctx context.Context, id int64, status string, closedAt *time.Time) error
	CountOpenByLine(ctx context.Context, lineID int64) (int, error)
	CloseByLine(ctx context.Context, lineID int64, now time.Time) error
}

// DeviceRepo 融冰设备仓储。
type DeviceRepo interface {
	Create(ctx context.Context, d *domain.Device) error
	Get(ctx context.Context, id int64) (*domain.Device, error)
	List(ctx context.Context, cursor, limit int64) ([]domain.Device, error)
	SetStatus(ctx context.Context, id, version int64, status string, now time.Time) error
}

// TicketRepo 作业票仓储。
type TicketRepo interface {
	Create(ctx context.Context, t *domain.Ticket) error
	Get(ctx context.Context, id int64) (*domain.Ticket, error)
	List(ctx context.Context, lineID int64, status string, cursor, limit int64) ([]domain.Ticket, error)
	SetStatus(ctx context.Context, id, version int64, status string, now time.Time) error
	ListByLineWithStatuses(ctx context.Context, lineID int64, statuses []string) ([]domain.Ticket, error)
	ListUpcoming(ctx context.Context, status string, before time.Time) ([]domain.Ticket, error)
	ListOverlappingByDevice(ctx context.Context, deviceID int64, from, to time.Time) ([]domain.Ticket, error)
}

// MeasureRepo 措施仓储。
type MeasureRepo interface {
	Create(ctx context.Context, m *domain.Measure) error
	Get(ctx context.Context, id int64) (*domain.Measure, error)
	ListByTicket(ctx context.Context, ticketID int64) ([]domain.Measure, error)
	Confirm(ctx context.Context, id, version int64, by string, at time.Time) error
	ReleaseByTicket(ctx context.Context, ticketID int64, now time.Time) error
	ListExpiring(ctx context.Context, before time.Time) ([]domain.Measure, error)
}

// BatchRepo 融冰批次仓储。
type BatchRepo interface {
	Create(ctx context.Context, b *domain.Batch) error
	Get(ctx context.Context, id int64) (*domain.Batch, error)
	GetByTicket(ctx context.Context, ticketID int64) (*domain.Batch, error)
	List(ctx context.Context, status string, cursor, limit int64) ([]domain.Batch, error)
	SetStatus(ctx context.Context, id, version int64, status string, now time.Time, sealedAt, completedAt *time.Time) error
	AddSections(ctx context.Context, batchID int64, sectionIDs []int64) error
	SectionIDs(ctx context.Context, batchID int64) ([]int64, error)
	FindLateBatch(ctx context.Context, sectionID int64, observedAt time.Time) (*int64, error)
	CountOpenByLine(ctx context.Context, lineID int64) (int, error)
	ListUnfinished(ctx context.Context) ([]domain.Batch, error)
}

// ReadingRepo 巡检读数仓储（只增）。
type ReadingRepo interface {
	Create(ctx context.Context, r *domain.Reading) error
	ListByBatch(ctx context.Context, batchID int64) ([]domain.Reading, error)
	LastOfBatch(ctx context.Context, batchID int64) (*domain.Reading, error)
}

// PermitRepo 调度许可仓储。
type PermitRepo interface {
	Create(ctx context.Context, p *domain.Permit) error
	Get(ctx context.Context, id int64) (*domain.Permit, error)
	GetByBatch(ctx context.Context, batchID int64) (*domain.Permit, error)
	List(ctx context.Context, status string, cursor, limit int64) ([]domain.Permit, error)
	SetStatus(ctx context.Context, id, version int64, status, reason string, now time.Time) error
	ListDueExpired(ctx context.Context, now time.Time) ([]domain.Permit, error)
}

// RestorationRepo 复电记录仓储。
type RestorationRepo interface {
	Create(ctx context.Context, r *domain.Restoration) error
	Get(ctx context.Context, id int64) (*domain.Restoration, error)
	GetByBatch(ctx context.Context, batchID int64) (*domain.Restoration, error)
	List(ctx context.Context, status string, cursor, limit int64) ([]domain.Restoration, error)
	SetReviewed(ctx context.Context, id, version int64, reviewer, decision, reason, status string, reviewedAt time.Time, releasedAt *time.Time) error
}

// IdemRepo 幂等键仓储。
type IdemRepo interface {
	GetIdem(ctx context.Context, scope, key string) (*IdemRecord, error)
	SaveIdem(ctx context.Context, scope, key, reqHash, body string, status int) error
}

// IdemRecord 幂等响应记录。
type IdemRecord struct {
	RequestHash  string
	ResponseBody string
	StatusCode   int
}

// JobRepo 后台作业仓储。
type JobRepo interface {
	Enqueue(ctx context.Context, run *domain.JobRun) error
	GetByDedupeKey(ctx context.Context, key string) (*domain.JobRun, error)
	DueRuns(ctx context.Context, now time.Time, limit int) ([]domain.JobRun, error)
	MarkRunning(ctx context.Context, id int64) error
	MarkDone(ctx context.Context, id int64, now time.Time) error
	MarkFailed(ctx context.Context, id int64, attempts int, nextRetry time.Time, errMsg string, now time.Time) error
	MarkDead(ctx context.Context, id int64, errMsg string, now time.Time) error
	GetState(ctx context.Context, name string) (string, error)
	SetState(ctx context.Context, name, cursor string, now time.Time) error
	List(ctx context.Context, status string, cursor, limit int64) ([]domain.JobRun, error)
}

// Repos 聚合全部仓储接口，服务层依赖本聚合。
type Repos struct {
	Lines        LineRepo
	Sections     SectionRepo
	Circuits     CircuitRepo
	Stations     StationRepo
	Rules        RuleRepo
	Observations ObservationRepo
	Warnings     WarningRepo
	Devices      DeviceRepo
	Tickets      TicketRepo
	Measures     MeasureRepo
	Batches      BatchRepo
	Readings     ReadingRepo
	Permits      PermitRepo
	Restorations RestorationRepo
	Idem         IdemRepo
	Jobs         JobRepo
	Tx           TxManager
}
