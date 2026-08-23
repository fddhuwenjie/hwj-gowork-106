// Package service 业务编排层：串联领域规则与仓储事务。
package service

import (
	"context"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// LineService 输电线路服务。
type LineService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewLineService 创建线路服务。
func NewLineService(r repository.Repos, clk clock.Clock) *LineService {
	return &LineService{r: r, clk: clk}
}

// Create 线路建档。
func (s *LineService) Create(ctx context.Context, l *domain.Line, actor string) (*domain.Line, error) {
	if err := l.Validate(); err != nil {
		return nil, err
	}
	now := s.clk.Now()
	l.Status = domain.StatusActive
	l.CreatedAt, l.UpdatedAt = now, now
	if err := s.r.Lines.Create(ctx, l); err != nil {
		return nil, err
	}
	s.record(ctx, "line", l.ID, domain.AuditCreate, actor, l)
	return l, nil
}

// Get 读取线路。
func (s *LineService) Get(ctx context.Context, id int64) (*domain.Line, error) {
	return s.r.Lines.Get(ctx, id)
}

// List 分页查询线路。
func (s *LineService) List(ctx context.Context, status string, cursor, limit int64) ([]domain.Line, error) {
	return s.r.Lines.List(ctx, status, cursor, limit)
}

// SetStatus 启用/停用线路（停用保留审计；有未关闭批次或票时禁止停用）。
func (s *LineService) SetStatus(ctx context.Context, id, version int64, target, actor string) (*domain.Line, error) {
	line, err := s.r.Lines.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := domain.EnsureTransition("line", line.Status, target); err != nil {
		return nil, err
	}
	if target == domain.StatusDisabled {
		if err := s.ensureNoOpenWork(ctx, id); err != nil {
			return nil, err
		}
	}
	if err := s.r.Lines.SetStatus(ctx, id, version, target, s.clk.Now()); err != nil {
		return nil, err
	}
	s.record(ctx, "line", id, domain.AuditDisable, actor, map[string]any{"target": target})
	return s.r.Lines.Get(ctx, id)
}

func (s *LineService) ensureNoOpenWork(ctx context.Context, lineID int64) error {
	n, err := s.r.Batches.CountOpenByLine(ctx, lineID)
	if err != nil {
		return err
	}
	if n > 0 {
		return domain.RuleViolation("线路存在未关闭融冰批次，禁止停用")
	}
	active := []string{
		domain.TicketDraft, domain.TicketSubmitted, domain.TicketApproved,
		domain.TicketIsolated, domain.TicketExecuting, domain.TicketSealed,
	}
	tickets, err := s.r.Tickets.ListByLineWithStatuses(ctx, lineID, active)
	if err != nil {
		return err
	}
	if len(tickets) > 0 {
		return domain.RuleViolation("线路存在未关闭作业票，禁止停用")
	}
	return nil
}

func (s *LineService) record(ctx context.Context, entity string, id int64, action, actor string, detail any) {
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: entity, EntityID: id, Action: action, Actor: actor,
		Detail: detail, CreatedAt: s.clk.Now(),
	})
}
