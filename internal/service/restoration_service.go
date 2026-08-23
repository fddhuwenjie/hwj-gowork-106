package service

import (
	"context"
	"time"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// RestorationService 复电服务：申请、复核与许可签发（四眼原则）。
type RestorationService struct {
	r         repository.Repos
	clk       clock.Clock
	permitTTL time.Duration
}

// NewRestorationService 创建复电服务。
func NewRestorationService(r repository.Repos, clk clock.Clock, permitTTL time.Duration) *RestorationService {
	return &RestorationService{r: r, clk: clk, permitTTL: permitTTL}
}

// ReviewResult 复核结果：复电记录与（通过时）签发的许可。
type ReviewResult struct {
	Restoration *domain.Restoration `json:"restoration"`
	Permit      *domain.Permit      `json:"permit,omitempty"`
}

// Apply 复电申请：批次须已 sealed；每批次仅一条申请。
func (s *RestorationService) Apply(ctx context.Context, batchID int64, applicant, idemKey, actor string) (*domain.Restoration, error) {
	if applicant == "" {
		return nil, domain.Validation("复电申请人 applicant 不能为空")
	}
	b, err := s.r.Batches.Get(ctx, batchID)
	if err != nil {
		return nil, err
	}
	if b.Status != domain.BatchSealed {
		return nil, domain.Newf(domain.CodeRuleViolation, "批次状态 %s 不允许申请复电（须已封存）", b.Status)
	}
	existing, err := s.r.Restorations.GetByBatch(ctx, batchID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, domain.Conflict("该批次已存在复电申请")
	}
	now := s.clk.Now()
	rs := &domain.Restoration{
		BatchID: batchID, Applicant: applicant, AppliedAt: now,
		Status: domain.RestorationApplied, IdemKey: idemKey,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.r.Restorations.Create(ctx, rs); err != nil {
		return nil, err
	}
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "restoration", EntityID: rs.ID, Action: domain.AuditCreate,
		Actor: actor, Detail: rs, CreatedAt: now,
	})
	return rs, nil
}

// Review 复电复核与许可签发（事务 T4）：
// 四眼原则 → 风险校验（读数达标/无未闭环预警）→ 签发许可、释放措施、
// 票 closed、批次 completed、线路预警闭环；任一失败完整回滚。
func (s *RestorationService) Review(ctx context.Context, id, version int64, reviewer string, approve bool, reason, actor string) (*ReviewResult, error) {
	var permit *domain.Permit
	err := s.r.Tx.InTx(ctx, func(ctx context.Context) error {
		rs, err := s.r.Restorations.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := rs.CheckReviewer(reviewer); err != nil {
			return err
		}
		target := domain.RestorationReleased
		if !approve {
			target = domain.RestorationRejected
		}
		if err := domain.EnsureTransition("restoration", rs.Status, target); err != nil {
			return err
		}
		now := s.clk.Now()
		if !approve {
			if reason == "" {
				return domain.Validation("驳回必须填写原因 reason")
			}
			if err := s.r.Restorations.SetReviewed(ctx, id, version, reviewer, "rejected", reason, target, now, nil); err != nil {
				return err
			}
			return audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
				EntityType: "restoration", EntityID: id, Action: domain.AuditReview,
				Actor: actor, Detail: map[string]any{"decision": "rejected", "reason": reason}, CreatedAt: now,
			})
		}

		b, err := s.r.Batches.Get(ctx, rs.BatchID)
		if err != nil {
			return err
		}
		if err := domain.EnsureTransition("batch", b.Status, domain.BatchCompleted); err != nil {
			return err
		}
		// 复电前置条件：读数完整达标 + 无未闭环预警
		sectionIDs, err := s.r.Batches.SectionIDs(ctx, b.ID)
		if err != nil {
			return err
		}
		readings, err := s.r.Readings.ListByBatch(ctx, b.ID)
		if err != nil {
			return err
		}
		rule, err := s.r.Rules.Enabled(ctx)
	if rule == nil {
		return domain.RuleViolation("当前风险规则缺失")
	}
		if err != nil {
			return err
		}
		openWarnings, err := s.r.Warnings.CountOpenByLine(ctx, b.LineID)
		if err != nil {
			return err
		}
		if gaps := domain.RestorationReady(sectionIDs, readings, rule.SafeThicknessMM, openWarnings); len(gaps) > 0 {
			return domain.Newf(domain.CodeRuleViolation, "复电前置条件未满足，风险未消除").
				WithDetail("gaps", gaps)
		}

		t, err := s.r.Tickets.Get(ctx, b.TicketID)
		if err != nil {
			return err
		}
		if err := s.r.Restorations.SetReviewed(ctx, id, version, reviewer, "approved", "", target, now, &now); err != nil {
			return err
		}
		permit = &domain.Permit{
			PermitNo: "PERMIT-" + b.BatchNo, BatchID: b.ID, TicketID: b.TicketID,
			IssuedBy: reviewer, IssuedAt: now, ExpiresAt: now.Add(s.permitTTL),
			Status: domain.PermitIssued, CreatedAt: now, UpdatedAt: now,
		}
		if rs.IdemKey != "" {
			permit.IdemKey = rs.IdemKey + "-permit"
		}
		if err := s.r.Permits.Create(ctx, permit); err != nil {
			return err
		}
		if err := s.r.Measures.ReleaseByTicket(ctx, b.TicketID, now); err != nil {
			return err
		}
		if err := s.r.Tickets.SetStatus(ctx, t.ID, t.Version, domain.TicketClosed, now); err != nil {
			return err
		}
		if err := s.r.Batches.SetStatus(ctx, b.ID, b.Version, domain.BatchCompleted, now, nil, &now); err != nil {
			return err
		}
		if err := s.r.Warnings.CloseByLine(ctx, b.LineID, now); err != nil {
			return err
		}
		if err := audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
			EntityType: "restoration", EntityID: id, Action: domain.AuditReview,
			Actor: actor, Detail: map[string]any{"decision": "approved"}, CreatedAt: now,
		}); err != nil {
			return err
		}
		return audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
			EntityType: "permit", EntityID: permit.ID, Action: domain.AuditIssue,
			Actor: reviewer, Detail: permit, CreatedAt: now,
		})
	})
	if err != nil {
		return nil, err
	}
	rs, err := s.r.Restorations.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return &ReviewResult{Restoration: rs, Permit: permit}, nil
}

// List 分页查询复电记录。
func (s *RestorationService) List(ctx context.Context, status string, cursor, limit int64) ([]domain.Restoration, error) {
	return s.r.Restorations.List(ctx, status, cursor, limit)
}
