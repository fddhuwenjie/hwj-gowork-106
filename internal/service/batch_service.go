package service

import (
	"context"
	"encoding/json"
	"fmt"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// BatchService 融冰批次服务：作业启用、封存快照、巡检复测、失败重试入队。
type BatchService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewBatchService 创建批次服务。
func NewBatchService(r repository.Repos, clk clock.Clock) *BatchService {
	return &BatchService{r: r, clk: clk}
}

// Activate 窗口隔离与作业启用（事务 T1）：
// 校核设备能力覆盖 + 全部区段隔离/接地措施已确认且覆盖窗口 → 票置 isolated。
func (s *BatchService) Activate(ctx context.Context, ticketID, version int64, actor string) (*domain.Ticket, error) {
	err := s.r.Tx.InTx(ctx, func(ctx context.Context) error {
		t, err := s.r.Tickets.Get(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := domain.EnsureTransition("ticket", t.Status, domain.TicketIsolated); err != nil {
			return err
		}
		line, err := s.r.Lines.Get(ctx, t.LineID)
		if err != nil {
			return err
		}
		dev, err := s.r.Devices.Get(ctx, t.DeviceID)
		if err != nil {
			return err
		}
		sections, err := s.r.Circuits.SectionsOfCircuit(ctx, t.CircuitID)
		if err != nil {
			return err
		}
		if err := domain.CheckCovers(dev, line, sections); err != nil {
			return err
		}
		measures, err := s.r.Measures.ListByTicket(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := domain.CheckMeasuresComplete(sections, measures, t.WindowStart, t.WindowEnd); err != nil {
			return err
		}
		if err := s.r.Tickets.SetStatus(ctx, ticketID, version, domain.TicketIsolated, s.clk.Now()); err != nil {
			return err
		}
		return audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
			EntityType: "ticket", EntityID: ticketID, Action: domain.AuditActivate,
			Actor: actor, CreatedAt: s.clk.Now(),
			Detail: map[string]any{"device_id": dev.ID, "sections": len(sections)},
		})
	})
	if err != nil {
		return nil, err
	}
	return s.r.Tickets.Get(ctx, ticketID)
}

// Seal 融冰封存（事务 T2）：冻结拓扑/覆冰/规则/设备快照，创建批次并推进票至 executing。
func (s *BatchService) Seal(ctx context.Context, ticketID, version int64, actor, idemKey string) (*domain.Batch, error) {
	var batchID int64
	err := s.r.Tx.InTx(ctx, func(ctx context.Context) error {
		t, err := s.r.Tickets.Get(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := domain.EnsureTransition("ticket", t.Status, domain.TicketExecuting); err != nil {
			return err
		}
		existing, err := s.r.Batches.GetByTicket(ctx, ticketID)
		if err != nil {
			return err
		}
		if existing != nil {
			return domain.Conflict("作业票已存在融冰批次")
		}
		rule, err := s.r.Rules.Enabled(ctx)
		if err != nil {
			return err
		}
		if rule == nil {
			return domain.RuleViolation("无启用的风险规则版本，禁止封存")
		}
		line, err := s.r.Lines.Get(ctx, t.LineID)
		if err != nil {
			return err
		}
		circuit, err := s.r.Circuits.Get(ctx, t.CircuitID)
		if err != nil {
			return err
		}
		dev, err := s.r.Devices.Get(ctx, t.DeviceID)
		if err != nil {
			return err
		}
		sections, err := s.r.Circuits.SectionsOfCircuit(ctx, t.CircuitID)
		if err != nil {
			return err
		}
		now := s.clk.Now()

		topo := domain.TopologySnapshotData{Line: *line, Circuit: *circuit, Sections: sections, FrozenAt: now}
		topoJSON, err := json.Marshal(topo)
		if err != nil {
			return err
		}
		devJSON, err := json.Marshal(dev)
		if err != nil {
			return err
		}
		icing := map[int64]domain.IcingPoint{}
		sectionIDs := make([]int64, 0, len(sections))
		for _, sec := range sections {
			sectionIDs = append(sectionIDs, sec.ID)
			obs, err := s.r.Observations.LatestBySection(ctx, sec.ID)
			if err != nil {
				return err
			}
			if obs != nil {
				icing[sec.ID] = domain.IcingPoint{
					ObservationID: obs.ID, ThicknessMM: obs.ThicknessMM,
					Level: obs.Level, ObservedAt: obs.ObservedAt,
				}
			}
		}
		icingJSON, err := json.Marshal(icing)
		if err != nil {
			return err
		}

		b := &domain.Batch{
			BatchNo:          "BATCH-" + t.TicketNo,
			TicketID:         t.ID,
			LineID:           t.LineID,
			CircuitID:        t.CircuitID,
			RuleVersionID:    rule.ID,
			DeviceSnapshot:   string(devJSON),
			TopologySnapshot: string(topoJSON),
			IcingSnapshot:    string(icingJSON),
			Status:           domain.BatchExecuting,
			IdemKey:          idemKey,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if err := s.r.Batches.Create(ctx, b); err != nil {
			return err
		}
		if err := s.r.Batches.AddSections(ctx, b.ID, sectionIDs); err != nil {
			return err
		}
		if err := s.r.Tickets.SetStatus(ctx, ticketID, version, domain.TicketExecuting, now); err != nil {
			return err
		}
		batchID = b.ID
		return audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
			EntityType: "batch", EntityID: b.ID, Action: domain.AuditSeal,
			Actor: actor, CreatedAt: now,
			Detail: map[string]any{"batch_no": b.BatchNo, "rule_version_id": rule.ID, "sections": sectionIDs},
		})
	})
	if err != nil {
		return nil, err
	}
	return s.r.Batches.Get(ctx, batchID)
}

// AddReading 追加巡检读数：批次执行中、区段属于快照、时间单调不减。
func (s *BatchService) AddReading(ctx context.Context, batchID int64, rd *domain.Reading, actor string) (*domain.Reading, error) {
	b, err := s.r.Batches.Get(ctx, batchID)
	if err != nil {
		return nil, err
	}
	if b.Status != domain.BatchExecuting && b.Status != domain.BatchFailed {
		return nil, domain.RuleViolation("仅执行中或失败待重试的批次可追加巡检读数")
	}
	rd.BatchID = batchID
	if err := rd.Validate(); err != nil {
		return nil, err
	}
	sectionIDs, err := s.r.Batches.SectionIDs(ctx, batchID)
	if err != nil {
		return nil, err
	}
	found := false
	for _, sid := range sectionIDs {
		if sid == rd.SectionID {
			found = true
			break
		}
	}
	if !found {
		return nil, domain.Validation("读数区段不属于批次封存快照")
	}
	last, err := s.r.Readings.LastOfBatch(ctx, batchID)
	if err != nil {
		return nil, err
	}
	if err := domain.CheckReadingOrder(last, rd.MeasuredAt); err != nil {
		return nil, err
	}
	if last == nil {
		rd.Seq = 1
	} else {
		rd.Seq = last.Seq + 1
	}
	rd.CreatedAt = s.clk.Now()
	if err := s.r.Readings.Create(ctx, rd); err != nil {
		return nil, err
	}
	s.record(ctx, batchID, domain.AuditUpdate, actor, rd)
	return rd, nil
}

// Finish 融冰封存与巡检复测（事务 T3）：
// 读数完整覆盖快照区段且全部不高于安全阈值 → 批次 sealed、票 sealed。
func (s *BatchService) Finish(ctx context.Context, batchID, version int64, actor string) (*domain.Batch, error) {
	err := s.r.Tx.InTx(ctx, func(ctx context.Context) error {
		b, err := s.r.Batches.Get(ctx, batchID)
		if err != nil {
			return err
		}
		if err := domain.EnsureTransition("batch", b.Status, domain.BatchSealed); err != nil {
			return err
		}
		if err := s.checkReadingsQualified(ctx, b); err != nil {
			return err
		}
		t, err := s.r.Tickets.Get(ctx, b.TicketID)
		if err != nil {
			return err
		}
		now := s.clk.Now()
		if err := s.r.Batches.SetStatus(ctx, batchID, version, domain.BatchSealed, now, &now, nil); err != nil {
			return err
		}
		if err := s.r.Tickets.SetStatus(ctx, t.ID, t.Version, domain.TicketSealed, now); err != nil {
			return err
		}
		return audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
			EntityType: "batch", EntityID: batchID, Action: domain.AuditSeal,
			Actor: actor, CreatedAt: now, Detail: map[string]any{"result": "sealed"},
		})
	})
	if err != nil {
		return nil, err
	}
	return s.r.Batches.Get(ctx, batchID)
}

// Fail 标记批次失败并入队重试作业。
func (s *BatchService) Fail(ctx context.Context, batchID, version int64, actor, reason string, maxAttempts int) (*domain.Batch, error) {
	b, err := s.r.Batches.Get(ctx, batchID)
	if err != nil {
		return nil, err
	}
	transitionErr := domain.EnsureTransition("batch", b.Status, domain.BatchFailed)
	if transitionErr != nil && b.Status != domain.BatchFailed {
		return nil, transitionErr
	}
	if b.Status == domain.BatchFailed {
		s.record(ctx, batchID, domain.AuditFail, actor, map[string]any{"reason": reason, "repeated": true})
	}
	now := s.clk.Now()
	if err := s.r.Batches.SetStatus(ctx, batchID, version, domain.BatchFailed, now, nil, nil); err != nil {
		return nil, err
	}
	run := &domain.JobRun{
		JobName: "batch-recheck", Kind: domain.JobKindBatchRecheck,
		Payload: fmt.Sprintf(`{"batch_id":%d}`, batchID),
		Status:  domain.JobPending, MaxAttempts: maxAttempts,
		NextRetryAt: now, DedupeKey: fmt.Sprintf("batch-recheck-%d", batchID),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.r.Jobs.Enqueue(ctx, run); err != nil {
		if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeConflict {
			return nil, err
		}
	}
	s.record(ctx, batchID, domain.AuditFail, actor, map[string]any{"reason": reason})
	return s.r.Batches.Get(ctx, batchID)
}

// RecheckFailed 失败作业重试处理器：读数补齐且达标则转 sealed。
func (s *BatchService) RecheckFailed(ctx context.Context, batchID int64) error {
	b, err := s.r.Batches.Get(ctx, batchID)
	if err != nil {
		return err
	}
	if b.Status != domain.BatchFailed {
		return nil // 已被人工处理
	}
	return s.r.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.checkReadingsQualified(ctx, b); err != nil {
			return err
		}
		t, err := s.r.Tickets.Get(ctx, b.TicketID)
		if err != nil {
			return err
		}
		now := s.clk.Now()
		if err := s.r.Batches.SetStatus(ctx, b.ID, b.Version, domain.BatchSealed, now, &now, nil); err != nil {
			return err
		}
		return s.r.Tickets.SetStatus(ctx, t.ID, t.Version, domain.TicketSealed, now)
	})
}

// checkReadingsQualified 校验读数完整覆盖且全部达标。
func (s *BatchService) checkReadingsQualified(ctx context.Context, b *domain.Batch) error {
	sectionIDs, err := s.r.Batches.SectionIDs(ctx, b.ID)
	if err != nil {
		return err
	}
	readings, err := s.r.Readings.ListByBatch(ctx, b.ID)
	if err != nil {
		return err
	}
	rule, err := s.r.Rules.Get(ctx, b.RuleVersionID)
	if err != nil {
		return err
	}
	if missing := domain.MissingSections(sectionIDs, readings); len(missing) > 0 {
		return domain.Newf(domain.CodeRuleViolation, "巡检读数未完整覆盖批次区段").
			WithDetail("missing_section_ids", missing)
	}
	if bad := domain.UnqualifiedSections(readings, rule.SafeThicknessMM); len(bad) > 0 {
		return domain.Newf(domain.CodeRuleViolation, "存在复测超标区段，风险未消除").
			WithDetail("unqualified_section_ids", bad).
			WithDetail("safe_thickness_mm", rule.SafeThicknessMM)
	}
	return nil
}

// Get 读取批次（含快照区段）。
func (s *BatchService) Get(ctx context.Context, id int64) (*domain.Batch, error) {
	b, err := s.r.Batches.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	b.SectionIDs, err = s.r.Batches.SectionIDs(ctx, id)
	return b, err
}

// List 分页查询批次。
func (s *BatchService) List(ctx context.Context, status string, cursor, limit int64) ([]domain.Batch, error) {
	return s.r.Batches.List(ctx, status, cursor, limit)
}

// Readings 读取批次全部读数。
func (s *BatchService) Readings(ctx context.Context, batchID int64) ([]domain.Reading, error) {
	return s.r.Readings.ListByBatch(ctx, batchID)
}

func (s *BatchService) record(ctx context.Context, id int64, action, actor string, detail any) {
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "batch", EntityID: id, Action: action, Actor: actor,
		Detail: detail, CreatedAt: s.clk.Now(),
	})
}
