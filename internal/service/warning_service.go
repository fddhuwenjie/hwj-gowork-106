package service

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
	"icesvc/internal/repository/sqlite"
)

// WarningScanBatch 单次扫描最大处理条数。
const WarningScanBatch = 500

// WarningService 覆冰预警服务。
type WarningService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewWarningService 创建预警服务。
func NewWarningService(r repository.Repos, clk clock.Clock) *WarningService {
	return &WarningService{r: r, clk: clk}
}

// ScanOnce 增量预警扫描（事务：预警生成与游标推进原子提交，游标落库支持重启恢复）。
// 迟到观测只归档不生成预警；无启用规则时仅推进游标。
func (s *WarningService) ScanOnce(ctx context.Context) (int, error) {
	created := 0
	err := s.r.Tx.InTx(ctx, func(ctx context.Context) error {
		cursorStr, err := s.r.Jobs.GetState(ctx, domain.JobStateWarningScan)
		if err != nil {
			return err
		}
		afterID := sqlite.ParseCursor(cursorStr)
		obs, err := s.r.Observations.ListAfterID(ctx, afterID, WarningScanBatch)
		if err != nil {
			return err
		}
		if len(obs) == 0 {
			return nil
		}
		rule, err := s.r.Rules.Enabled(ctx)
		if err != nil {
			return err
		}
		var lastID int64
		for _, o := range obs {
			lastID = o.ID
			if o.Late || rule == nil {
				continue
			}
			level := domain.EvaluateLevel(rule, o.ThicknessMM, o.WindMS)
			if level == domain.LevelNone {
				continue
			}
			w := &domain.Warning{
				RuleVersionID: rule.ID,
				SectionID:     o.SectionID,
				ObservationID: o.ID,
				Level:         level,
				Message: fmt.Sprintf("区段 %d 覆冰 %.1fmm 达到 %s 级别（规则版本 %s）",
					o.SectionID, o.ThicknessMM, level, rule.VersionNo),
				Status:    domain.WarningOpen,
				CreatedAt: s.clk.Now(),
			}
			if err := s.r.Warnings.Create(ctx, w); err != nil {
				if de, ok := err.(*domain.Error); ok && de.Code == domain.CodeConflict {
					continue // 同一观测重复扫描：幂等跳过
				}
				return err
			}
			created++
		}
		return s.r.Jobs.SetState(ctx, domain.JobStateWarningScan, strconv.FormatInt(lastID, 10), s.clk.Now())
	})
	return created, err
}

// Ack 确认预警。
func (s *WarningService) Ack(ctx context.Context, id int64, actor string) (*domain.Warning, error) {
	return s.setStatus(ctx, id, domain.WarningAcknowledged, actor)
}

// Close 闭环预警。
func (s *WarningService) Close(ctx context.Context, id int64, actor string) (*domain.Warning, error) {
	w, err := s.r.Warnings.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if w.Status == domain.WarningAcknowledged {
		return nil, domain.RuleViolation("已确认预警不能直接闭环")
	}
	return s.setStatus(ctx, id, domain.WarningClosed, actor)
}

func (s *WarningService) setStatus(ctx context.Context, id int64, target, actor string) (*domain.Warning, error) {
	w, err := s.r.Warnings.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := domain.EnsureTransition("warning", w.Status, target); err != nil {
		return nil, err
	}
	var closedAt *time.Time
	if target == domain.WarningClosed {
		t := s.clk.Now()
		closedAt = &t
	}
	if err := s.r.Warnings.SetStatus(ctx, id, target, closedAt); err != nil {
		return nil, err
	}
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "warning", EntityID: id, Action: domain.AuditUpdate,
		Actor: actor, Detail: map[string]any{"target": target}, CreatedAt: s.clk.Now(),
	})
	return s.r.Warnings.Get(ctx, id)
}

// List 分页查询预警。
func (s *WarningService) List(ctx context.Context, status string, sectionID, cursor, limit int64) ([]domain.Warning, error) {
	return s.r.Warnings.List(ctx, status, sectionID, cursor, limit)
}
