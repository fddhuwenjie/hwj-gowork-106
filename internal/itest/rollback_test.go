package itest

import (
	"context"
	"errors"
	"math"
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
	// 剩余小时须按有效截止时间计算（非负）：截止 we，查询时刻 we-2h → 剩余 2 小时。
	for _, it := range items {
		if it.RemainingHours < 0 {
			t.Fatalf("剩余小时不得为负, 实际 %v", it.RemainingHours)
		}
		if math.Abs(it.RemainingHours-2) > 1e-6 {
			t.Fatalf("剩余小时期望 2.0, 实际 %v", it.RemainingHours)
		}
	}
	// 1 小时阈值内查不到
	items, err = s.Queries.ExpiringMeasures(chainCtx, 1)
	if err != nil || len(items) != 0 {
		t.Fatalf("1 小时阈值内应无措施, 实际 %d", len(items))
	}
}
