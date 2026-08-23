package service

import (
	"context"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// TicketService 作业票服务：窗口申报、冲突校核、审批与撤销。
type TicketService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewTicketService 创建作业票服务。
func NewTicketService(r repository.Repos, clk clock.Clock) *TicketService {
	return &TicketService{r: r, clk: clk}
}

// Create 融冰窗口申报（草稿）。
func (s *TicketService) Create(ctx context.Context, t *domain.Ticket, actor string) (*domain.Ticket, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	line, err := s.r.Lines.Get(ctx, t.LineID)
	if err != nil {
		return nil, err
	}
	if !line.Active() {
		return nil, domain.RuleViolation("线路已停用，禁止申报作业票")
	}
	circuit, err := s.r.Circuits.Get(ctx, t.CircuitID)
	if err != nil {
		return nil, err
	}
	if circuit.LineID != t.LineID {
		return nil, domain.Validation("作业票回路不属于该线路")
	}
	if circuit.Status != domain.StatusActive {
		return nil, domain.RuleViolation("回路已停用，禁止申报作业票")
	}
	dev, err := s.r.Devices.Get(ctx, t.DeviceID)
	if err != nil {
		return nil, err
	}
	if dev.Status != domain.StatusActive {
		return nil, domain.RuleViolation("融冰设备已停用，禁止申报作业票")
	}
	now := s.clk.Now()
	t.Status = domain.TicketDraft
	t.CreatedAt, t.UpdatedAt = now, now
	if err := s.r.Tickets.Create(ctx, t); err != nil {
		return nil, err
	}
	s.record(ctx, t.ID, domain.AuditCreate, actor, t)
	return t, nil
}

// Submit 提交申报。
func (s *TicketService) Submit(ctx context.Context, id, version int64, actor string) (*domain.Ticket, error) {
	return s.transition(ctx, id, version, domain.TicketSubmitted, actor, nil)
}

// Approve 审批通过：校核同回路/相邻互感区段窗口冲突。
func (s *TicketService) Approve(ctx context.Context, id, version int64, actor string) (*domain.Ticket, error) {
	return s.transition(ctx, id, version, domain.TicketApproved, actor, func(ctx context.Context, t *domain.Ticket) error {
		mySections, err := s.r.Circuits.SectionsOfCircuit(ctx, t.CircuitID)
		if err != nil {
			return err
		}
		others, err := s.r.Tickets.ListByLineWithStatuses(ctx, t.LineID, domain.ConflictingTicketStatuses())
		if err != nil {
			return err
		}
		for i := range others {
			o := &others[i]
			if o.ID == t.ID {
				continue
			}
			oSections, err := s.r.Circuits.SectionsOfCircuit(ctx, o.CircuitID)
			if err != nil {
				return err
			}
			if domain.CheckWindowConflict(t, mySections, o, oSections) {
				return domain.Newf(domain.CodeWindowConflict,
					"与作业票 %s 窗口冲突（同回路或相邻互感区段）", o.TicketNo).
					WithDetail("conflict_ticket_id", o.ID)
			}
		}
		return nil
	})
}

// Cancel 撤销作业票：draft/submitted/approved 均可撤销为 cancelled。
// 撤销在单事务内推进状态、释放已确认安全措施并写入审计（动作 cancel、原因 reason），
// 保证窗口取消后不悬挂未解除的隔离/接地措施。
func (s *TicketService) Cancel(ctx context.Context, id, version int64, actor, reason string) (*domain.Ticket, error) {
	if reason == "" {
		return nil, domain.Validation("撤销原因 reason 不能为空")
	}
	err := s.r.Tx.InTx(ctx, func(ctx context.Context) error {
		t, err := s.r.Tickets.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := domain.EnsureTransition("ticket", t.Status, domain.TicketCancelled); err != nil {
			return err
		}
		now := s.clk.Now()
		if err := s.r.Tickets.SetStatus(ctx, id, version, domain.TicketCancelled, now); err != nil {
			return err
		}
		// 释放已确认措施：审批通过后可能已布置并确认隔离/接地，撤销时不得遗留。
		if err := s.r.Measures.ReleaseByTicket(ctx, id, now); err != nil {
			return err
		}
		return audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
			EntityType: "ticket", EntityID: id, Action: domain.AuditCancel,
			Actor: actor, CreatedAt: now,
			Detail: map[string]any{"from": t.Status, "to": domain.TicketCancelled, "reason": reason},
		})
	})
	if err != nil {
		return nil, err
	}
	return s.r.Tickets.Get(ctx, id)
}

// Get 读取作业票。
func (s *TicketService) Get(ctx context.Context, id int64) (*domain.Ticket, error) {
	return s.r.Tickets.Get(ctx, id)
}

// List 分页查询作业票。
func (s *TicketService) List(ctx context.Context, lineID int64, status string, cursor, limit int64) ([]domain.Ticket, error) {
	return s.r.Tickets.List(ctx, lineID, status, cursor, limit)
}

// transition 通用状态推进：乐观锁 + 转换表 + 附加校验。
func (s *TicketService) transition(ctx context.Context, id, version int64, target, actor string,
	check func(ctx context.Context, t *domain.Ticket) error) (*domain.Ticket, error) {
	t, err := s.r.Tickets.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := domain.EnsureTransition("ticket", t.Status, target); err != nil {
		return nil, err
	}
	if check != nil {
		if err := check(ctx, t); err != nil {
			return nil, err
		}
	}
	if err := s.r.Tickets.SetStatus(ctx, id, version, target, s.clk.Now()); err != nil {
		return nil, err
	}
	s.record(ctx, id, domain.AuditUpdate, actor, map[string]any{"from": t.Status, "to": target})
	return s.r.Tickets.Get(ctx, id)
}

func (s *TicketService) record(ctx context.Context, id int64, action, actor string, detail any) {
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "ticket", EntityID: id, Action: action, Actor: actor,
		Detail: detail, CreatedAt: s.clk.Now(),
	})
}
