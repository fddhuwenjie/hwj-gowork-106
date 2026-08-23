package itest

import (
	"context"
	"strings"
	"testing"
	"time"

	"icesvc/internal/domain"
)

// chainCtx 测试上下文。
var chainCtx = context.Background()

// makeTicket 创建并提交一张票。
func makeTicket(t *testing.T, s *stack, f fixture, no string, ws, we time.Time) *domain.Ticket {
	t.Helper()
	tk, err := s.Tickets.Create(chainCtx, &domain.Ticket{
		TicketNo: no, LineID: f.LineID, CircuitID: f.CircuitID, DeviceID: f.DeviceID,
		Applicant: "调度员甲", WindowStart: ws, WindowEnd: we,
	}, "tester")
	if err != nil {
		t.Fatalf("申报作业票失败: %v", err)
	}
	tk, err = s.Tickets.Submit(chainCtx, tk.ID, tk.Version, "tester")
	if err != nil {
		t.Fatalf("提交作业票失败: %v", err)
	}
	return tk
}

// addConfirmedMeasures 为票的全部区段布置并确认隔离+接地措施。
func addConfirmedMeasures(t *testing.T, s *stack, f fixture, ticketID int64, from, until time.Time) {
	t.Helper()
	for _, secID := range []int64{f.Section1, f.Section2} {
		for _, mtype := range []string{domain.MeasureIsolation, domain.MeasureGrounding} {
			m, err := s.Measures.Add(chainCtx, ticketID, &domain.Measure{
				SectionID: secID, Type: mtype, AppliedBy: "运维乙",
				EffectiveFrom: from, EffectiveUntil: until,
			}, "tester")
			if err != nil {
				t.Fatalf("布置措施失败: %v", err)
			}
			if _, err := s.Measures.Confirm(chainCtx, m.ID, m.Version, "运维丙", "tester"); err != nil {
				t.Fatalf("确认措施失败: %v", err)
			}
		}
	}
}

// TestFullChain 完整业务链：建档→预警→窗口→措施→启用→封存→复测→复核→放行。
func TestFullChain(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	// 1. 厚覆冰观测 → 预警扫描生成告警
	obs, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1,
		ObservedAt: testBase, ThicknessMM: 25, TemperatureC: -4, WindMS: 6, HumidityPct: 90,
	}, "tester")
	if err != nil {
		t.Fatalf("记录观测失败: %v", err)
	}
	if obs.Level != domain.LevelAlarm {
		t.Fatalf("期望 alarm 等级, 实际 %s", obs.Level)
	}
	created, err := s.Warnings.ScanOnce(chainCtx)
	if err != nil || created != 1 {
		t.Fatalf("预警扫描异常: created=%d err=%v", created, err)
	}
	warnings, err := s.Warnings.List(chainCtx, domain.WarningOpen, 0, 0, 10)
	if err != nil || len(warnings) != 1 {
		t.Fatalf("期望 1 条 open 预警, 实际 %d", len(warnings))
	}

	// 2. 窗口申报与审批
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-2026-001", ws, we)
	tk, err = s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatalf("审批失败: %v", err)
	}
	if tk.Status != domain.TicketApproved {
		t.Fatalf("期望 approved, 实际 %s", tk.Status)
	}

	// 3. 措施（有效期覆盖窗口）→ 作业启用（事务 T1）
	addConfirmedMeasures(t, s, f, tk.ID, testBase.Add(30*time.Minute), testBase.Add(5*time.Hour))
	tk, err = s.Batches.Activate(chainCtx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatalf("作业启用失败: %v", err)
	}
	if tk.Status != domain.TicketIsolated {
		t.Fatalf("期望 isolated, 实际 %s", tk.Status)
	}

	// 4. 融冰封存（事务 T2）：快照冻结
	batch, err := s.Batches.Seal(chainCtx, tk.ID, tk.Version, "调度长", "seal-key-1")
	if err != nil {
		t.Fatalf("封存失败: %v", err)
	}
	if batch.Status != domain.BatchExecuting {
		t.Fatalf("期望 executing, 实际 %s", batch.Status)
	}
	if batch.RuleVersionID != f.RuleID {
		t.Fatalf("快照规则版本不匹配")
	}
	if !strings.Contains(batch.TopologySnapshot, "S01") || !strings.Contains(batch.DeviceSnapshot, "DC-01") {
		t.Fatalf("快照内容不完整: %s / %s", batch.TopologySnapshot, batch.DeviceSnapshot)
	}

	// 未完成区段查询：两个区段都缺读数
	unfinished, err := s.Queries.UnfinishedSections(chainCtx)
	if err != nil || len(unfinished) != 2 {
		t.Fatalf("期望 2 个未完成区段, 实际 %d", len(unfinished))
	}

	// 5. 巡检读数（时间有序、全覆盖、达标）；时钟推进模拟作业过程
	s.Clk.Advance(3 * time.Hour)
	for i, secID := range []int64{f.Section1, f.Section2} {
		_, err := s.Batches.AddReading(chainCtx, batch.ID, &domain.Reading{
			SectionID: secID, MeasuredAt: testBase.Add(2*time.Hour + time.Duration(i)*30*time.Minute),
			ThicknessMM: 2.5, MeasuredBy: "巡检丁",
		}, "tester")
		if err != nil {
			t.Fatalf("追加读数失败: %v", err)
		}
	}

	// 6. 融冰封存与巡检复测（事务 T3）
	batch, err = s.Batches.Finish(chainCtx, batch.ID, batch.Version, "调度长")
	if err != nil {
		t.Fatalf("复测封存失败: %v", err)
	}
	if batch.Status != domain.BatchSealed || batch.SealedAt == nil {
		t.Fatalf("期望 sealed 且记录封存时间, 实际 %s", batch.Status)
	}

	// 7. 风险未消除（预警未闭环）时复电复核必须拒绝
	rs, err := s.Restorations.Apply(chainCtx, batch.ID, "申请人戊", "apply-key-1", "tester")
	if err != nil {
		t.Fatalf("复电申请失败: %v", err)
	}
	if _, err := s.Restorations.Review(chainCtx, rs.ID, rs.Version, "复核人己", true, "", "tester"); err == nil {
		t.Fatalf("存在 open 预警时复核必须失败")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeRuleViolation {
		t.Fatalf("期望 RULE_VIOLATION, 实际 %v", err)
	}

	// 闭环预警后复核通过（事务 T4）
	if _, err := s.Warnings.Close(chainCtx, warnings[0].ID, "运检"); err != nil {
		t.Fatalf("闭环预警失败: %v", err)
	}
	result, err := s.Restorations.Review(chainCtx, rs.ID, rs.Version, "复核人己", true, "", "tester")
	if err != nil {
		t.Fatalf("复电复核失败: %v", err)
	}
	if result.Permit == nil || result.Permit.Status != domain.PermitIssued {
		t.Fatalf("期望签发许可")
	}
	if result.Restoration.Status != domain.RestorationReleased {
		t.Fatalf("期望 released, 实际 %s", result.Restoration.Status)
	}

	// 8. 终态校验：票 closed、批次 completed、措施释放
	tk, _ = s.Tickets.Get(chainCtx, tk.ID)
	if tk.Status != domain.TicketClosed {
		t.Fatalf("票期望 closed, 实际 %s", tk.Status)
	}
	batch, _ = s.Batches.Get(chainCtx, batch.ID)
	if batch.Status != domain.BatchCompleted {
		t.Fatalf("批次期望 completed, 实际 %s", batch.Status)
	}
	measures, _ := s.Measures.ListByTicket(chainCtx, tk.ID)
	for _, m := range measures {
		if m.Status != domain.MeasureReleased {
			t.Fatalf("措施期望 released, 实际 %s", m.Status)
		}
	}

	// 9. 迟到观测：只归档原批次，不改变已签发许可
	late, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1,
		ObservedAt:  testBase.Add(90 * time.Minute), // 封存之前
		ThicknessMM: 30, TemperatureC: -5, WindMS: 7, HumidityPct: 92,
	}, "tester")
	if err != nil {
		t.Fatalf("迟到观测记录失败: %v", err)
	}
	if !late.Late || late.BatchID == nil || *late.BatchID != batch.ID {
		t.Fatalf("迟到观测未正确归档: late=%v batch=%v", late.Late, late.BatchID)
	}
	if _, err := s.Warnings.ScanOnce(chainCtx); err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	open, _ := s.Warnings.List(chainCtx, domain.WarningOpen, 0, 0, 10)
	if len(open) != 0 {
		t.Fatalf("迟到观测不得生成新预警")
	}
	permit, err := s.Repos.Permits.GetByBatch(chainCtx, batch.ID)
	if err != nil || permit == nil || permit.Status != domain.PermitIssued {
		t.Fatalf("迟到观测不得改变已签发许可")
	}
}

// TestFourEyes 四眼原则：申请人与复核人必须不同。
func TestFourEyes(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	batch := chainToSealedBatch(t, s, f)
	rs, err := s.Restorations.Apply(chainCtx, batch.ID, "申请人戊", "", "tester")
	if err != nil {
		t.Fatalf("申请失败: %v", err)
	}
	if _, err := s.Restorations.Review(chainCtx, rs.ID, rs.Version, "申请人戊", true, "", "tester"); err == nil {
		t.Fatalf("同一人复核必须失败")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeRuleViolation {
		t.Fatalf("期望 RULE_VIOLATION, 实际 %v", err)
	}
}

// chainToSealedBatch 快速构造 sealed 批次（无预警干扰）。
func chainToSealedBatch(t *testing.T, s *stack, f fixture) *domain.Batch {
	t.Helper()
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-"+time.Now().Format("150405.000000"), ws, we)
	var err error
	tk, err = s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatalf("审批失败: %v", err)
	}
	addConfirmedMeasures(t, s, f, tk.ID, testBase.Add(30*time.Minute), testBase.Add(5*time.Hour))
	tk, err = s.Batches.Activate(chainCtx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatalf("启用失败: %v", err)
	}
	batch, err := s.Batches.Seal(chainCtx, tk.ID, tk.Version, "调度长", "")
	if err != nil {
		t.Fatalf("封存失败: %v", err)
	}
	for i, secID := range []int64{f.Section1, f.Section2} {
		if _, err := s.Batches.AddReading(chainCtx, batch.ID, &domain.Reading{
			SectionID: secID, MeasuredAt: testBase.Add(2*time.Hour + time.Duration(i)*30*time.Minute),
			ThicknessMM: 2.0, MeasuredBy: "巡检丁",
		}, "tester"); err != nil {
			t.Fatalf("读数失败: %v", err)
		}
	}
	batch, err = s.Batches.Finish(chainCtx, batch.ID, batch.Version, "调度长")
	if err != nil {
		t.Fatalf("复测封存失败: %v", err)
	}
	return batch
}
