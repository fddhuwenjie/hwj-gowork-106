package domain

// transitions 状态转换表：entity -> from -> []to。
var transitions = map[string]map[string][]string{
	"line": {
		StatusActive:   {StatusDisabled},
		StatusDisabled: {StatusActive},
	},
	"section": {
		StatusActive:   {StatusDisabled},
		StatusDisabled: {StatusActive},
	},
	"rule": {
		RuleDraft:    {RuleEnabled, RuleDisabled},
		RuleEnabled:  {RuleDisabled},
		RuleDisabled: {RuleEnabled},
	},
	"ticket": {
		TicketDraft:     {TicketSubmitted, TicketCancelled},
		TicketSubmitted: {TicketApproved, TicketCancelled},
		TicketApproved:  {TicketIsolated, TicketCancelled},
		TicketIsolated:  {TicketExecuting},
		TicketExecuting: {TicketSealed},
		TicketSealed:    {TicketClosed},
	},
	"measure": {
		MeasureApplied:   {MeasureConfirmed},
		MeasureConfirmed: {MeasureReleased},
	},
	"batch": {
		BatchExecuting: {BatchSealed, BatchFailed},
		BatchSealed:    {BatchCompleted},
		BatchFailed:    {BatchSealed, BatchFailed},
	},
	"permit": {
		PermitIssued: {PermitRevoked, PermitExpired},
	},
	"restoration": {
		RestorationApplied: {RestorationReleased, RestorationRejected},
	},
	"warning": {
		WarningOpen:         {WarningAcknowledged, WarningClosed},
		WarningAcknowledged: {WarningClosed},
	},
	"job": {
		JobPending: {JobRunning},
		JobRunning: {JobDone, JobFailed},
		JobFailed:  {JobPending, JobDead},
	},
}

// CanTransition 判断实体是否允许 from → to 转换。
func CanTransition(entity, from, to string) bool {
	fm, ok := transitions[entity]
	if !ok {
		return false
	}
	for _, t := range fm[from] {
		if t == to {
			return true
		}
	}
	return false
}

// EnsureTransition 校验转换合法性，非法时返回 STATE_ILLEGAL。
func EnsureTransition(entity, from, to string) error {
	if !CanTransition(entity, from, to) {
		return StateIllegal(entity, from, to)
	}
	return nil
}
