package service

import (
	"context"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// TopologyService 区段与回路拓扑服务。
type TopologyService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewTopologyService 创建拓扑服务。
func NewTopologyService(r repository.Repos, clk clock.Clock) *TopologyService {
	return &TopologyService{r: r, clk: clk}
}

// AddSection 区段建档；线路存在未关闭批次时拓扑冻结。
func (s *TopologyService) AddSection(ctx context.Context, lineID int64, sec *domain.Section, actor string) (*domain.Section, error) {
	line, err := s.r.Lines.Get(ctx, lineID)
	if err != nil {
		return nil, err
	}
	if !line.Active() {
		return nil, domain.RuleViolation("线路已停用，禁止新增区段")
	}
	if err := s.ensureTopologyMutable(ctx, lineID); err != nil {
		return nil, err
	}
	sec.LineID = lineID
	if err := sec.Validate(); err != nil {
		return nil, err
	}
	now := s.clk.Now()
	sec.Status = domain.StatusActive
	sec.CreatedAt, sec.UpdatedAt = now, now
	if err := s.r.Sections.Create(ctx, sec); err != nil {
		return nil, err
	}
	s.record(ctx, "section", sec.ID, domain.AuditCreate, actor, sec)
	return sec, nil
}

// SetSectionStatus 区段启用/停用（拓扑冻结时禁止）。
func (s *TopologyService) SetSectionStatus(ctx context.Context, id, version int64, target, actor string) (*domain.Section, error) {
	sec, err := s.r.Sections.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := domain.EnsureTransition("section", sec.Status, target); err != nil {
		return nil, err
	}
	if err := s.ensureTopologyMutable(ctx, sec.LineID); err != nil {
		return nil, err
	}
	if err := s.r.Sections.SetStatus(ctx, id, version, target, s.clk.Now()); err != nil {
		return nil, err
	}
	s.record(ctx, "section", id, domain.AuditDisable, actor, map[string]any{"target": target})
	return s.r.Sections.Get(ctx, id)
}

// ListSections 分页查询区段。
func (s *TopologyService) ListSections(ctx context.Context, lineID, cursor, limit int64) ([]domain.Section, error) {
	return s.r.Sections.ListByLine(ctx, lineID, cursor, limit)
}

// CreateCircuit 回路建档；覆盖区段须属于同一线路。
func (s *TopologyService) CreateCircuit(ctx context.Context, lineID int64, c *domain.Circuit, actor string) (*domain.Circuit, error) {
	line, err := s.r.Lines.Get(ctx, lineID)
	if err != nil {
		return nil, err
	}
	if !line.Active() {
		return nil, domain.RuleViolation("线路已停用，禁止新增回路")
	}
	if err := s.ensureTopologyMutable(ctx, lineID); err != nil {
		return nil, err
	}
	c.LineID = lineID
	if err := c.Validate(); err != nil {
		return nil, err
	}
	sections, err := s.r.Sections.GetByIDs(ctx, c.SectionIDs)
	if err != nil {
		return nil, err
	}
	uniqueSectionIDs := map[int64]struct{}{}
	for _, sectionID := range c.SectionIDs {
		uniqueSectionIDs[sectionID] = struct{}{}
	}
	if len(sections) != len(uniqueSectionIDs) {
		return nil, domain.Validation("回路覆盖区段存在无效 ID")
	}
	for _, sec := range sections {
		if sec.LineID != lineID {
			return nil, domain.Newf(domain.CodeValidation, "区段 %s 不属于线路 %s", sec.Code, line.Code)
		}
		if sec.Status != domain.StatusActive {
			return nil, domain.Newf(domain.CodeValidation, "区段 %s 已停用", sec.Code)
		}
	}
	now := s.clk.Now()
	c.Status = domain.StatusActive
	c.CreatedAt, c.UpdatedAt = now, now
	// 回路行与区段关联行必须原子写入：任一关联失败整体回滚，禁止留下部分数据。
	if err := s.r.Tx.InTx(ctx, func(ctx context.Context) error {
		return s.r.Circuits.Create(ctx, c)
	}); err != nil {
		return nil, err
	}
	s.record(ctx, "circuit", c.ID, domain.AuditCreate, actor, c)
	return c, nil
}

// ListCircuits 列出线路回路。
func (s *TopologyService) ListCircuits(ctx context.Context, lineID int64) ([]domain.Circuit, error) {
	return s.r.Circuits.ListByLine(ctx, lineID)
}

// ensureTopologyMutable 拓扑冻结判定：存在未关闭批次时禁止变更。
func (s *TopologyService) ensureTopologyMutable(ctx context.Context, lineID int64) error {
	n, err := s.r.Batches.CountOpenByLine(ctx, lineID)
	if err != nil {
		return err
	}
	if n > 0 {
		return domain.Frozen("线路存在未关闭融冰批次，拓扑已冻结")
	}
	return nil
}

func (s *TopologyService) record(ctx context.Context, entity string, id int64, action, actor string, detail any) {
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: entity, EntityID: id, Action: action, Actor: actor,
		Detail: detail, CreatedAt: s.clk.Now(),
	})
}
