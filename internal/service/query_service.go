package service

import (
	"context"
	"time"

	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// UnfinishedSectionItem 计划融冰未完成区段。
type UnfinishedSectionItem struct {
	BatchID     int64  `json:"batch_id"`
	BatchNo     string `json:"batch_no"`
	TicketID    int64  `json:"ticket_id"`
	SectionID   int64  `json:"section_id"`
	SectionCode string `json:"section_code"`
	Reason      string `json:"reason"` // missing-reading / unqualified-reading
}

// DeviceConflictItem 设备窗口冲突对。
type DeviceConflictItem struct {
	DeviceID   int64  `json:"device_id"`
	DeviceCode string `json:"device_code"`
	TicketAID  int64  `json:"ticket_a_id"`
	TicketANo  string `json:"ticket_a_no"`
	TicketBID  int64  `json:"ticket_b_id"`
	TicketBNo  string `json:"ticket_b_no"`
}

// IcingTrendResult 覆冰连续增长趋势。
type IcingTrendResult struct {
	SectionID        int64                `json:"section_id"`
	SampleCount      int                  `json:"sample_count"`
	Growing          bool                 `json:"growing"`
	GrowthRateMMPerH float64              `json:"growth_rate_mm_per_h"`
	Observations     []domain.Observation `json:"observations"`
}

// ExpiringMeasureItem 隔离措施即将失效任务。
type ExpiringMeasureItem struct {
	Measure        domain.Measure `json:"measure"`
	TicketNo       string         `json:"ticket_no"`
	RemainingHours float64        `json:"remaining_hours"`
}

// RestorationGapItem 复电前置条件缺口。
type RestorationGapItem struct {
	BatchID     int64    `json:"batch_id"`
	BatchNo     string   `json:"batch_no"`
	BatchStatus string   `json:"batch_status"`
	Gaps        []string `json:"gaps"`
}

// QueryService 业务查询服务。
type QueryService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewQueryService 创建查询服务。
func NewQueryService(r repository.Repos, clk clock.Clock) *QueryService {
	return &QueryService{r: r, clk: clk}
}

// UnfinishedSections 计划融冰未完成区段：未关闭批次中缺读数或读数超标的区段。
func (s *QueryService) UnfinishedSections(ctx context.Context) ([]UnfinishedSectionItem, error) {
	batches, err := s.r.Batches.ListUnfinished(ctx)
	if err != nil {
		return nil, err
	}
	var out []UnfinishedSectionItem
	for _, b := range batches {
		sectionIDs, err := s.r.Batches.SectionIDs(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		readings, err := s.r.Readings.ListByBatch(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		rule, err := s.r.Rules.Get(ctx, b.RuleVersionID)
		if err != nil {
			return nil, err
		}
		codeOf := map[int64]string{}
		sections, err := s.r.Sections.GetByIDs(ctx, sectionIDs)
		if err != nil {
			return nil, err
		}
		for _, sec := range sections {
			codeOf[sec.ID] = sec.Code
		}
		for _, sid := range domain.MissingSections(sectionIDs, readings) {
			out = append(out, UnfinishedSectionItem{
				BatchID: b.ID, BatchNo: b.BatchNo, TicketID: b.TicketID,
				SectionID: sid, SectionCode: codeOf[sid], Reason: "missing-reading",
			})
		}
		for _, sid := range domain.UnqualifiedSections(readings, rule.SafeThicknessMM) {
			out = append(out, UnfinishedSectionItem{
				BatchID: b.ID, BatchNo: b.BatchNo, TicketID: b.TicketID,
				SectionID: sid, SectionCode: codeOf[sid], Reason: "unqualified-reading",
			})
		}
	}
	return out, nil
}

// DeviceConflicts 设备冲突：同一设备在时间范围内窗口重叠的票对。
func (s *QueryService) DeviceConflicts(ctx context.Context, from, to time.Time) ([]DeviceConflictItem, error) {
	devices, err := s.r.Devices.List(ctx, 0, 1000)
	if err != nil {
		return nil, err
	}
	var out []DeviceConflictItem
	for _, d := range devices {
		tickets, err := s.r.Tickets.ListOverlappingByDevice(ctx, d.ID, from, to)
		if err != nil {
			return nil, err
		}
		for i := 0; i < len(tickets); i++ {
			for j := i + 1; j < len(tickets); j++ {
				if tickets[i].Overlaps(&tickets[j]) {
					out = append(out, DeviceConflictItem{
						DeviceID: d.ID, DeviceCode: d.Code,
						TicketAID: tickets[i].ID, TicketANo: tickets[i].TicketNo,
						TicketBID: tickets[j].ID, TicketBNo: tickets[j].TicketNo,
					})
				}
			}
		}
	}
	return out, nil
}

// IcingTrend 覆冰连续增长趋势：最近 N 次观测严格递增判定与增速估算。
func (s *QueryService) IcingTrend(ctx context.Context, sectionID int64, limit int) (*IcingTrendResult, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	if _, err := s.r.Sections.Get(ctx, sectionID); err != nil {
		return nil, err
	}
	obs, err := s.r.Observations.RecentBySection(ctx, sectionID, limit)
	if err != nil {
		return nil, err
	}
	// 增长判定只看最近 3 条样本，增速也只基于最近样本区间，
	// 避免较早的旧观测/迟到观测污染增速。
	const trendSample = 3
	tail := obs
	if len(tail) > trendSample {
		tail = tail[len(tail)-trendSample:]
	}
	res := &IcingTrendResult{
		SectionID:    sectionID,
		SampleCount:  len(obs),
		Growing:      domain.IsGrowingTrend(obs, trendSample),
		Observations: obs,
	}
	if len(tail) >= 2 {
		first, last := tail[0], tail[len(tail)-1]
		hours := last.ObservedAt.Sub(first.ObservedAt).Hours()
		if hours > 0 {
			res.GrowthRateMMPerH = (last.ThicknessMM - first.ThicknessMM) / hours
		}
	}
	return res, nil
}

// ExpiringMeasures 隔离措施即将失效任务（未释放且所属票未关闭）。
func (s *QueryService) ExpiringMeasures(ctx context.Context, withinHours int) ([]ExpiringMeasureItem, error) {
	if withinHours <= 0 {
		withinHours = 4
	}
	now := s.clk.Now()
	measures, err := s.r.Measures.ListExpiring(ctx, now.Add(time.Duration(withinHours)*time.Hour))
	if err != nil {
		return nil, err
	}
	var out []ExpiringMeasureItem
	for _, m := range measures {
		t, err := s.r.Tickets.Get(ctx, m.TicketID)
		if err != nil {
			return nil, err
		}
		out = append(out, ExpiringMeasureItem{
			Measure:        m,
			TicketNo:       t.TicketNo,
			RemainingHours: m.EffectiveUntil.Sub(now).Hours(),
		})
	}
	return out, nil
}

// RestorationGaps 复电前置条件缺口：未关闭批次 + 已申请未复核的记录。
func (s *QueryService) RestorationGaps(ctx context.Context) ([]RestorationGapItem, error) {
	batches, err := s.r.Batches.ListUnfinished(ctx)
	if err != nil {
		return nil, err
	}
	var out []RestorationGapItem
	for _, b := range batches {
		sectionIDs, err := s.r.Batches.SectionIDs(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		readings, err := s.r.Readings.ListByBatch(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		rule, err := s.r.Rules.Get(ctx, b.RuleVersionID)
		if err != nil {
			return nil, err
		}
		openWarnings, err := s.r.Warnings.CountOpenByLine(ctx, b.LineID)
		if err != nil {
			return nil, err
		}
		gaps := domain.RestorationReady(sectionIDs, readings, rule.SafeThicknessMM, openWarnings)
		rs, err := s.r.Restorations.GetByBatch(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		if rs == nil {
			gaps = append(gaps, "not-applied")
		} else if rs.Status == domain.RestorationApplied {
			gaps = append(gaps, "pending-review")
		}
		if len(gaps) > 0 {
			out = append(out, RestorationGapItem{
				BatchID: b.ID, BatchNo: b.BatchNo, BatchStatus: b.Status, Gaps: gaps,
			})
		}
	}
	return out, nil
}
