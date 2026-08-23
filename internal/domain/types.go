package domain

// 通用启停状态。
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

// 风险规则版本状态。
const (
	RuleDraft    = "draft"
	RuleEnabled  = "enabled"
	RuleDisabled = "disabled"
)

// 覆冰等级。
const (
	LevelNone  = "none"
	LevelWarn  = "warn"
	LevelAlarm = "alarm"
)

// 作业票状态。
const (
	TicketDraft     = "draft"
	TicketSubmitted = "submitted"
	TicketApproved  = "approved"
	TicketIsolated  = "isolated"
	TicketExecuting = "executing"
	TicketSealed    = "sealed"
	TicketClosed    = "closed"
	TicketCancelled = "cancelled"
)

// 措施类型与状态。
const (
	MeasureIsolation = "isolation"
	MeasureGrounding = "grounding"

	MeasureApplied   = "applied"
	MeasureConfirmed = "confirmed"
	MeasureReleased  = "released"
)

// 融冰批次状态。
const (
	BatchExecuting = "executing"
	BatchSealed    = "sealed"
	BatchCompleted = "completed"
	BatchFailed    = "failed"
)

// 调度许可状态。
const (
	PermitIssued  = "issued"
	PermitRevoked = "revoked"
	PermitExpired = "expired"
)

// 复电记录状态。
const (
	RestorationApplied  = "applied"
	RestorationReleased = "released"
	RestorationRejected = "rejected"
)

// 预警状态。
const (
	WarningOpen         = "open"
	WarningAcknowledged = "acknowledged"
	WarningClosed       = "closed"
)

// 后台作业状态。
const (
	JobPending = "pending"
	JobRunning = "running"
	JobDone    = "done"
	JobFailed  = "failed"
	JobDead    = "dead"
)

// 后台作业类型。
const (
	JobKindUpcomingReminder = "upcoming-reminder"
	JobKindBatchRecheck     = "batch-recheck"
)

// 预警扫描游标名称。
const JobStateWarningScan = "warning-scan"

// 审计动作。
const (
	AuditCreate   = "create"
	AuditUpdate   = "update"
	AuditDisable  = "disable"
	AuditEnable   = "enable"
	AuditActivate = "activate"
	AuditSeal     = "seal"
	AuditReview   = "review"
	AuditIssue    = "issue"
	AuditRevoke   = "revoke"
	AuditExpire   = "expire"
	AuditCancel   = "cancel"
	AuditFail     = "fail"
	AuditLateObs  = "late-observation"
)
