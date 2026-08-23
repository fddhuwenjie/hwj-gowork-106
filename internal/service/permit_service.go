package service

import (
	"context"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// PermitService 调度许可服务：撤销与到期。
type PermitService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewPermitService 创建许可服务。
func NewPermitService(r repository.Repos, clk clock.Clock) *PermitService {
	return &PermitService{r: r, clk: clk}
}

// Revoke 撤销许可（乐观锁 + 审计）。
func (s *PermitService) Revoke(ctx context.Context, id, version int64, actor, reason string) (*domain.Permit, error) {
	p, err := s.r.Permits.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := domain.EnsureTransition("permit", p.Status, domain.PermitRevoked); err != nil {
		return nil, err
	}
	if reason == "" {
		return nil, domain.Validation("撤销原因 reason 不能为空")
	}
	if err := s.r.Permits.SetStatus(ctx, id, version, domain.PermitRevoked, reason, s.clk.Now()); err != nil {
		return nil, err
	}
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "permit", EntityID: id, Action: domain.AuditRevoke,
		Actor: actor, Detail: map[string]any{"reason": reason}, CreatedAt: s.clk.Now(),
	})
	return s.r.Permits.Get(ctx, id)
}

// ExpireDue 许可到期处理（后台作业调用），返回处理条数。
// 边界语义与 domain.Permit.Effective 一致：到达 expires_at 时刻即视为到期，
// 故截止时间取当前时钟，仓储以 expires_at <= now 命中边界许可。
func (s *PermitService) ExpireDue(ctx context.Context) (int, error) {
	due, err := s.r.Permits.ListDueExpired(ctx, s.clk.Now())
	if err != nil {
		return 0, err
	}
	now := s.clk.Now()
	n := 0
	for _, p := range due {
		if err := s.r.Permits.SetStatus(ctx, p.ID, p.Version, domain.PermitExpired, "到期自动失效", now); err != nil {
			return n, err
		}
		_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
			EntityType: "permit", EntityID: p.ID, Action: domain.AuditExpire,
			Actor: "system", Detail: map[string]any{"permit_no": p.PermitNo}, CreatedAt: now,
		})
		n++
	}
	return n, nil
}

// List 分页查询许可。
func (s *PermitService) List(ctx context.Context, status string, cursor, limit int64) ([]domain.Permit, error) {
	return s.r.Permits.List(ctx, status, cursor, limit)
}
