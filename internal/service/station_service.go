package service

import (
	"context"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// StationService 气象站服务。
type StationService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewStationService 创建气象站服务。
func NewStationService(r repository.Repos, clk clock.Clock) *StationService {
	return &StationService{r: r, clk: clk}
}

// Create 气象站建档：绑定线路与区段须存在且一致。
func (s *StationService) Create(ctx context.Context, st *domain.Station, actor string) (*domain.Station, error) {
	if err := st.Validate(); err != nil {
		return nil, err
	}
	line, err := s.r.Lines.Get(ctx, st.LineID)
	if err != nil {
		return nil, err
	}
	if !line.Active() {
		return nil, domain.RuleViolation("线路已停用，禁止新增气象站")
	}
	sec, err := s.r.Sections.Get(ctx, st.SectionID)
	if err != nil {
		return nil, err
	}
	if sec.LineID != st.LineID {
		return nil, domain.Validation("气象站绑定区段不属于该线路")
	}
	now := s.clk.Now()
	st.Status = domain.StatusActive
	st.CreatedAt, st.UpdatedAt = now, now
	if err := s.r.Stations.Create(ctx, st); err != nil {
		return nil, err
	}
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "station", EntityID: st.ID, Action: domain.AuditCreate,
		Actor: actor, Detail: st, CreatedAt: now,
	})
	return st, nil
}

// List 分页查询气象站。
func (s *StationService) List(ctx context.Context, lineID, cursor, limit int64) ([]domain.Station, error) {
	return s.r.Stations.List(ctx, lineID, cursor, limit)
}
