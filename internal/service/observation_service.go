package service

import (
	"context"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// ObservationService 覆冰观测服务。
type ObservationService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewObservationService 创建观测服务。
func NewObservationService(r repository.Repos, clk clock.Clock) *ObservationService {
	return &ObservationService{r: r, clk: clk}
}

// Record 记录观测：
//  1. 校验气象站与区段绑定关系；
//  2. 按启用规则计算覆冰等级；
//  3. 观测时间早于某批次封存时间的，判定为迟到观测，仅归档原批次，
//     不参与预警扫描，也不影响已签发许可。
func (s *ObservationService) Record(ctx context.Context, o *domain.Observation, actor string) (*domain.Observation, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	st, err := s.r.Stations.Get(ctx, o.StationID)
	if err != nil {
		return nil, err
	}
	if st.Status != domain.StatusActive {
		return nil, domain.RuleViolation("气象站已停用，禁止上报观测")
	}
	if st.SectionID != o.SectionID {
		return nil, domain.Validation("观测区段与气象站绑定区段不一致")
	}
	sec, err := s.r.Sections.Get(ctx, o.SectionID)
	if err != nil {
		return nil, err
	}
	if sec.LineID != st.LineID {
		return nil, domain.Validation("观测区段与气象站线路不一致")
	}

	rule, err := s.r.Rules.Enabled(ctx)
	if err != nil {
		return nil, err
	}
	o.Level = domain.EvaluateLevel(rule, o.ThicknessMM, o.WindMS)

	// 迟到观测归档
	lateBatch, err := s.r.Batches.FindLateBatch(ctx, o.SectionID, o.ObservedAt)
	if err != nil {
		return nil, err
	}
	if lateBatch != nil {
		o.Late = true
		o.BatchID = lateBatch
	}
	o.CreatedAt = s.clk.Now()
	if err := s.r.Observations.Create(ctx, o); err != nil {
		return nil, err
	}
	action := domain.AuditCreate
	if o.Late {
		action = domain.AuditLateObs
	}
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "observation", EntityID: o.ID, Action: action,
		Actor: actor, Detail: o, CreatedAt: s.clk.Now(),
	})
	return o, nil
}

// ListBySection 分页查询区段观测。
func (s *ObservationService) ListBySection(ctx context.Context, sectionID, cursor, limit int64) ([]domain.Observation, error) {
	observations, err := s.r.Observations.ListBySection(ctx, sectionID, cursor, limit)
	if err != nil {
		return nil, err
	}
	rule, err := s.r.Rules.Enabled(ctx)
	if err != nil {
		return nil, err
	}
	for i := range observations {
		if observations[i].Level == "" {
			observations[i].Level = domain.EvaluateLevel(rule, observations[i].ThicknessMM, observations[i].WindMS)
		}
	}
	return observations, nil
}
