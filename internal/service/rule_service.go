package service

import (
	"context"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// RuleService 风险规则版本服务。
type RuleService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewRuleService 创建规则服务。
func NewRuleService(r repository.Repos, clk clock.Clock) *RuleService {
	return &RuleService{r: r, clk: clk}
}

// Create 新建规则版本（draft）。
func (s *RuleService) Create(ctx context.Context, rv *domain.RuleVersion, actor string) (*domain.RuleVersion, error) {
	if err := rv.Validate(); err != nil {
		return nil, err
	}
	rv.Status = domain.RuleDraft
	rv.CreatedAt = s.clk.Now()
	if err := s.r.Rules.Create(ctx, rv); err != nil {
		return nil, err
	}
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "rule", EntityID: rv.ID, Action: domain.AuditCreate,
		Actor: actor, Detail: rv, CreatedAt: s.clk.Now(),
	})
	return rv, nil
}

// Enable 启用规则版本（事务：其余版本置 disabled，全库仅一个启用）。
func (s *RuleService) Enable(ctx context.Context, id int64, actor string) (*domain.RuleVersion, error) {
	err := s.r.Tx.InTx(ctx, func(ctx context.Context) error {
		rv, err := s.r.Rules.Get(ctx, id)
		if err != nil {
			return err
		}
		if rv.Status == domain.RuleDisabled {
			return domain.RuleViolation("已停用规则不能重新启用")
		}
		if err := domain.EnsureTransition("rule", rv.Status, domain.RuleEnabled); err != nil {
			return err
		}
		if err := s.r.Rules.DisableOthers(ctx, id); err != nil {
			return err
		}
		if err := s.r.Rules.Enable(ctx, id, s.clk.Now()); err != nil {
			return err
		}
		return audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
			EntityType: "rule", EntityID: id, Action: domain.AuditEnable,
			Actor: actor, Detail: map[string]any{"version_no": rv.VersionNo}, CreatedAt: s.clk.Now(),
		})
	})
	if err != nil {
		return nil, err
	}
	return s.r.Rules.Get(ctx, id)
}

// Enabled 读取当前启用版本（可能为 nil）。
func (s *RuleService) Enabled(ctx context.Context) (*domain.RuleVersion, error) {
	return s.r.Rules.Enabled(ctx)
}

// List 分页查询规则版本。
func (s *RuleService) List(ctx context.Context, cursor, limit int64) ([]domain.RuleVersion, error) {
	return s.r.Rules.List(ctx, cursor, limit)
}
