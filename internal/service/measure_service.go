package service

import (
	"context"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// MeasureService 接地与隔离措施服务。
type MeasureService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewMeasureService 创建措施服务。
func NewMeasureService(r repository.Repos, clk clock.Clock) *MeasureService {
	return &MeasureService{r: r, clk: clk}
}

// Add 布置措施：区段须属于票回路；有效期必须覆盖整个作业窗口。
func (s *MeasureService) Add(ctx context.Context, ticketID int64, m *domain.Measure, actor string) (*domain.Measure, error) {
	t, err := s.r.Tickets.Get(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	if t.Status != domain.TicketApproved && t.Status != domain.TicketIsolated {
		return nil, domain.RuleViolation("仅审批通过或已隔离的作业票可布置措施")
	}
	m.TicketID = ticketID
	if err := m.Validate(); err != nil {
		return nil, err
	}
	sectionIDs, err := s.r.Circuits.SectionIDs(ctx, t.CircuitID)
	if err != nil {
		return nil, err
	}
	// 措施只能绑定本票回路覆盖的区段（封存快照区段），
	// 不得借用同线路其他回路的区段，否则后续启用校验的覆盖关系会被扰乱。
	belongsToCircuit := false
	for _, sid := range sectionIDs {
		if sid == m.SectionID {
			belongsToCircuit = true
			break
		}
	}
	if !belongsToCircuit {
		return nil, domain.Validation("措施区段不属于本票回路")
	}
	if !m.CoversWindow(t.WindowStart, t.WindowEnd) {
		return nil, domain.Newf(domain.CodeMeasureIncomplete,
			"措施有效期 [%s,%s) 未覆盖整个作业窗口 [%s,%s)",
			m.EffectiveFrom.Format("2006-01-02 15:04:05"), m.EffectiveUntil.Format("2006-01-02 15:04:05"),
			t.WindowStart.Format("2006-01-02 15:04:05"), t.WindowEnd.Format("2006-01-02 15:04:05"))
	}
	now := s.clk.Now()
	m.AppliedAt = now
	m.Status = domain.MeasureApplied
	m.CreatedAt, m.UpdatedAt = now, now
	if err := s.r.Measures.Create(ctx, m); err != nil {
		return nil, err
	}
	s.record(ctx, m.ID, domain.AuditCreate, actor, m)
	return m, nil
}

// Confirm 确认措施（乐观锁）。
func (s *MeasureService) Confirm(ctx context.Context, id, version int64, confirmedBy, actor string) (*domain.Measure, error) {
	m, err := s.r.Measures.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := domain.EnsureTransition("measure", m.Status, domain.MeasureConfirmed); err != nil {
		return nil, err
	}
	if confirmedBy == "" {
		return nil, domain.Validation("确认人 confirmed_by 不能为空")
	}
	if err := s.r.Measures.Confirm(ctx, id, version, confirmedBy, s.clk.Now()); err != nil {
		return nil, err
	}
	s.record(ctx, id, domain.AuditUpdate, actor, map[string]any{"confirmed_by": confirmedBy})
	return s.r.Measures.Get(ctx, id)
}

// ListByTicket 列出票的全部措施。
func (s *MeasureService) ListByTicket(ctx context.Context, ticketID int64) ([]domain.Measure, error) {
	return s.r.Measures.ListByTicket(ctx, ticketID)
}

func (s *MeasureService) record(ctx context.Context, id int64, action, actor string, detail any) {
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "measure", EntityID: id, Action: action, Actor: actor,
		Detail: detail, CreatedAt: s.clk.Now(),
	})
}
