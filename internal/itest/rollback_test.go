package itest

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestTransactionRollback 事务完整回滚：fn 返回错误时，已写入内容全部撤销。
func TestTransactionRollback(t *testing.T) {
	s := newStack(t)
	ctx := chainCtx

	// InTx 内先写一条线路，再返回错误 → 必须整体回滚
	sentinel := errors.New("人为失败")
	err := s.Store.InTx(ctx, func(ctx context.Context) error {
		line := &domain.Line{Code: "L-ROLLBACK", Name: "回滚验证", VoltageLevel: "500kV",
			Status: domain.StatusActive, CreatedAt: s.Clk.Now(), UpdatedAt: s.Clk.Now()}
		if err := s.Repos.Lines.Create(ctx, line); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("应返回业务错误, 实际 %v", err)
	}
	lines, err := s.Repos.Lines.List(ctx, "", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		if l.Code == "L-ROLLBACK" {
			t.Fatalf("事务回滚后不应存在该线路")
		}
	}

	// 正常提交对照
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		line := &domain.Line{Code: "L-COMMIT", Name: "提交验证", VoltageLevel: "500kV",
			Status: domain.StatusActive, CreatedAt: s.Clk.Now(), UpdatedAt: s.Clk.Now()}
		return s.Repos.Lines.Create(ctx, line)
	})
	if err != nil {
		t.Fatal(err)
	}
	lines, _ = s.Repos.Lines.List(ctx, "", 0, 100)
	found := false
	for _, l := range lines {
		if l.Code == "L-COMMIT" {
			found = true
		}
	}
	if !found {
		t.Fatalf("正常提交应落库")
	}
}

// TestSealRollbackOnSectionFailure 封存事务中途失败完整回滚：
// 批次行、批次区段、票状态均不出现部分提交。
func TestSealRollbackOnSectionFailure(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ctx := chainCtx

	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-RB", ws, we)
	tk, _ = s.Tickets.Approve(ctx, tk.ID, tk.Version, "调度长")
	addConfirmedMeasures(t, s, f, tk.ID, ws, we)
	tk, err := s.Batches.Activate(ctx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}

	// 人为制造批次号 UNIQUE 冲突：先占用 'BATCH-T-RB'（引用另一张票保证 FK 合法）。
	// Seal 在写入批次行时冲突，事务回滚，票状态不得部分推进。
	tk2 := makeTicket(t, s, f, "T-RB2", ws, we)
	if _, err := s.Store.DB().Exec(
		`INSERT INTO batches(batch_no, ticket_id, line_id, circuit_id, rule_version_id,
		   device_snapshot, topology_snapshot, icing_snapshot, status, created_at, updated_at)
		 VALUES('BATCH-T-RB', ?, 1, 1, 1, '{}', '{}', '{}', 'failed', datetime('now'), datetime('now'))`,
		tk2.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Batches.Seal(ctx, tk.ID, tk.Version, "调度长", ""); err == nil {
		t.Fatalf("批次号冲突必须导致封存失败")
	}

	// 回滚校验：票仍 isolated、无新批次行
	tk, _ = s.Tickets.Get(ctx, tk.ID)
	if tk.Status != domain.TicketIsolated {
		t.Fatalf("封存失败后票必须保持 isolated, 实际 %s", tk.Status)
	}
	b, err := s.Repos.Batches.GetByTicket(ctx, tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if b != nil {
		t.Fatalf("封存失败后不得存在该票的批次")
	}
}

// TestSealRollbackMidwayOnSectionWrite 封存中途第二个区段快照写入失败必须整体回滚并允许重试。
//
// 复现目标：批次头(Batches.Create)先落库、随后批次区段(AddSections)在写第二条时失败，
// 接口返回错误但数据库里残留了批次头与部分区段，排除故障后重试封存又提示"批次已存在"。
// 期望：失败操作完整回滚（批次头、批次区段、票状态推进、审计均不残留），重试封存正常成功。
func TestSealRollbackMidwayOnSectionWrite(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ctx := chainCtx

	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-SECFAIL", ws, we)
	tk, _ = s.Tickets.Approve(ctx, tk.ID, tk.Version, "调度长")
	addConfirmedMeasures(t, s, f, tk.ID, ws, we)
	tk, err := s.Batches.Activate(ctx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}

	// 故障注入：在 batch_sections 上挂 BEFORE INSERT 触发器，仅当写入第二段时中止，
	// 精确模拟"第二个区段快照写入失败"。封存的批次头先写入，随后区段写入失败。
	sec2 := f.Section2
	inject := fmt.Sprintf(
		`CREATE TRIGGER trg_seal_section_fail BEFORE INSERT ON batch_sections
		 WHEN NEW.section_id = %d BEGIN
		   SELECT RAISE(ABORT, 'injected: second section snapshot write failed');
		 END`, sec2)
	if _, err := s.Store.DB().Exec(inject); err != nil {
		t.Fatalf("挂载故障触发器失败: %v", err)
	}
	t.Cleanup(func() {
		_, _ = s.Store.DB().Exec(`DROP TRIGGER IF EXISTS trg_seal_section_fail`)
	})

	// 封存必须因第二个区段写入失败而返回错误。
	if _, err := s.Batches.Seal(ctx, tk.ID, tk.Version, "调度长", "seal-retry-key"); err == nil {
		t.Fatalf("第二个区段快照写入失败时封存必须返回错误")
	}

	// 回滚校验：票仍 isolated，无残留批次行/批次区段/审计
	tk, _ = s.Tickets.Get(ctx, tk.ID)
	if tk.Status != domain.TicketIsolated {
		t.Fatalf("封存失败后票必须保持 isolated, 实际 %s", tk.Status)
	}
	if b, _ := s.Repos.Batches.GetByTicket(ctx, tk.ID); b != nil {
		t.Fatalf("封存失败后不得残留批次头")
	}
	var sectionRows int
	if err := s.Store.DB().QueryRow(
		`SELECT COUNT(1) FROM batch_sections bs JOIN batches b ON b.id = bs.batch_id
		 WHERE b.ticket_id = ?`, tk.ID).Scan(&sectionRows); err != nil {
		t.Fatal(err)
	}
	if sectionRows != 0 {
		t.Fatalf("封存失败后不得残留任何批次区段, 实际 %d", sectionRows)
	}
	var auditRows int
	if err := s.Store.DB().QueryRow(
		`SELECT COUNT(1) FROM audits WHERE entity_type='batch' AND action='seal'`).Scan(&auditRows); err != nil {
		t.Fatal(err)
	}
	if auditRows != 0 {
		t.Fatalf("封存失败后不得残留 seal 审计, 实际 %d", auditRows)
	}

	// 排除故障：撤销触发器后重试封存，应正常成功（而非提示批次已存在）。
	if _, err := s.Store.DB().Exec(`DROP TRIGGER IF EXISTS trg_seal_section_fail`); err != nil {
		t.Fatal(err)
	}
	batch, err := s.Batches.Seal(ctx, tk.ID, tk.Version, "调度长", "seal-retry-key")
	if err != nil {
		t.Fatalf("排除故障后重试封存必须成功, 实际 %v", err)
	}
	if batch.Status != domain.BatchExecuting {
		t.Fatalf("重试封存后批次应 executing, 实际 %s", batch.Status)
	}
	// 重试封存应完整写入全部区段快照
	ids, err := s.Repos.Batches.SectionIDs(ctx, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 {
		t.Fatalf("重试封存后批次区段应完整覆盖 2 段, 实际 %d", len(ids))
	}
	// 票应推进至 executing
	tk, _ = s.Tickets.Get(ctx, tk.ID)
	if tk.Status != domain.TicketExecuting {
		t.Fatalf("重试封存后票应 executing, 实际 %s", tk.Status)
	}
}

// TestReviewRollbackOnRisk 复电复核事务回滚：
// 风险未消除时，复核结论、许可、措施、票/批次状态均不出现部分提交。
func TestReviewRollbackOnRisk(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	// 观测厚冰 → open 预警（风险未消除）
	if _, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1, ObservedAt: testBase,
		ThicknessMM: 22, TemperatureC: -4, WindMS: 6, HumidityPct: 90,
	}, "tester"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Warnings.ScanOnce(chainCtx); err != nil {
		t.Fatal(err)
	}

	batch := chainToSealedBatch(t, s, f)
	rs, err := s.Restorations.Apply(chainCtx, batch.ID, "戊", "", "tester")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.Restorations.Review(chainCtx, rs.ID, rs.Version, "己", true, "", "tester"); err == nil {
		t.Fatalf("风险未消除必须复核失败")
	}

	// 回滚校验
	rs, _ = s.Repos.Restorations.Get(chainCtx, rs.ID)
	if rs.Status != domain.RestorationApplied || rs.Reviewer != "" {
		t.Fatalf("复核失败后申请必须保持 applied 且无复核人, 实际 %+v", rs)
	}
	permit, _ := s.Repos.Permits.GetByBatch(chainCtx, batch.ID)
	if permit != nil {
		t.Fatalf("复核失败后不得存在许可")
	}
	measures, _ := s.Measures.ListByTicket(chainCtx, batch.TicketID)
	for _, m := range measures {
		if m.Status != domain.MeasureConfirmed {
			t.Fatalf("复核失败后措施必须保持 confirmed, 实际 %s", m.Status)
		}
	}
	tk, _ := s.Tickets.Get(chainCtx, batch.TicketID)
	if tk.Status != domain.TicketSealed {
		t.Fatalf("票必须保持 sealed, 实际 %s", tk.Status)
	}
}

// TestMeasureExpireQuery 隔离措施即将失效任务查询。
func TestMeasureExpireQuery(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-EXP", ws, we)
	tk, _ = s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长")
	addConfirmedMeasures(t, s, f, tk.ID, ws.Add(-time.Minute), we)
	if _, err := s.Batches.Activate(chainCtx, tk.ID, tk.Version, "调度长"); err != nil {
		t.Fatal(err)
	}

	// 时钟推进到窗口结束前 2 小时：4 小时阈值内应查到
	s.Clk.Set(we.Add(-2 * time.Hour))
	items, err := s.Queries.ExpiringMeasures(chainCtx, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 4 {
		t.Fatalf("期望 4 条即将失效措施, 实际 %d", len(items))
	}
	// 1 小时阈值内查不到
	items, err = s.Queries.ExpiringMeasures(chainCtx, 1)
	if err != nil || len(items) != 0 {
		t.Fatalf("1 小时阈值内应无措施, 实际 %d", len(items))
	}
}
