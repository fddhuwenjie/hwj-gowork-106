package itest

import (
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestWindowBoundary 窗口时间边界：左闭右开 [start, end)。
func TestWindowBoundary(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	// A: [10:00, 12:00) 审批通过
	a := makeTicket(t, s, f, "T-A", testBase.Add(2*time.Hour), testBase.Add(4*time.Hour))
	if _, err := s.Tickets.Approve(chainCtx, a.ID, a.Version, "调度长"); err != nil {
		t.Fatalf("A 审批失败: %v", err)
	}

	// B: [12:00, 14:00) 与 A 首尾相接，左闭右开不冲突
	b := makeTicket(t, s, f, "T-B", testBase.Add(4*time.Hour), testBase.Add(6*time.Hour))
	if _, err := s.Tickets.Approve(chainCtx, b.ID, b.Version, "调度长"); err != nil {
		t.Fatalf("首尾相接窗口不应冲突: %v", err)
	}

	// C: [11:00, 13:00) 与 A 重叠，必须冲突
	c := makeTicket(t, s, f, "T-C", testBase.Add(3*time.Hour), testBase.Add(5*time.Hour))
	if _, err := s.Tickets.Approve(chainCtx, c.ID, c.Version, "调度长"); err == nil {
		t.Fatalf("重叠窗口必须冲突")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeWindowConflict {
		t.Fatalf("期望 WINDOW_CONFLICT, 实际 %v", err)
	}
}

// TestAdjacentSectionConflict 相邻互感区段窗口冲突。
func TestAdjacentSectionConflict(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ctx := chainCtx

	// 新增区段 S03(seq=3, 与 S02 相邻) 与 S05(seq=5, 不相邻)
	sec3, err := s.Topology.AddSection(ctx, f.LineID, &domain.Section{
		Code: "S03", SeqNo: 3, StartTower: "T041", EndTower: "T060", LengthKM: 7,
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	sec5, err := s.Topology.AddSection(ctx, f.LineID, &domain.Section{
		Code: "S05", SeqNo: 5, StartTower: "T080", EndTower: "T099", LengthKM: 6,
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	c2, err := s.Topology.CreateCircuit(ctx, f.LineID, &domain.Circuit{
		Code: "C2", Name: "二回", SectionIDs: []int64{sec3.ID},
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	c3, err := s.Topology.CreateCircuit(ctx, f.LineID, &domain.Circuit{
		Code: "C3", Name: "三回", SectionIDs: []int64{sec5.ID},
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}

	ws, we := testBase.Add(time.Hour), testBase.Add(3*time.Hour)
	// 主票：回路 C1（含 S01,S02）
	a := makeTicket(t, s, f, "T-A1", ws, we)
	if _, err := s.Tickets.Approve(ctx, a.ID, a.Version, "调度长"); err != nil {
		t.Fatal(err)
	}

	// 回路 C2（S03 与 S02 相邻互感）窗口重叠 → 冲突
	tkB, err := s.Tickets.Create(ctx, &domain.Ticket{
		TicketNo: "T-B1", LineID: f.LineID, CircuitID: c2.ID, DeviceID: f.DeviceID,
		Applicant: "乙", WindowStart: testBase.Add(2 * time.Hour), WindowEnd: testBase.Add(4 * time.Hour),
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	tkB, _ = s.Tickets.Submit(ctx, tkB.ID, tkB.Version, "tester")
	if _, err := s.Tickets.Approve(ctx, tkB.ID, tkB.Version, "调度长"); err == nil {
		t.Fatalf("相邻互感区段重叠窗口必须冲突")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeWindowConflict {
		t.Fatalf("期望 WINDOW_CONFLICT, 实际 %v", err)
	}

	// 回路 C3（S05 不相邻）窗口重叠 → 不冲突
	tkC, err := s.Tickets.Create(ctx, &domain.Ticket{
		TicketNo: "T-C1", LineID: f.LineID, CircuitID: c3.ID, DeviceID: f.DeviceID,
		Applicant: "丙", WindowStart: testBase.Add(2 * time.Hour), WindowEnd: testBase.Add(4 * time.Hour),
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	tkC, _ = s.Tickets.Submit(ctx, tkC.ID, tkC.Version, "tester")
	if _, err := s.Tickets.Approve(ctx, tkC.ID, tkC.Version, "调度长"); err != nil {
		t.Fatalf("非相邻区段不应冲突: %v", err)
	}
}

// TestMeasureWindowValidity 措施有效期边界：必须覆盖整个作业窗口。
func TestMeasureWindowValidity(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-M", ws, we)
	if _, err := s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长"); err != nil {
		t.Fatal(err)
	}

	// 边界恰好相等：允许
	m, err := s.Measures.Add(chainCtx, tk.ID, &domain.Measure{
		SectionID: f.Section1, Type: domain.MeasureIsolation, AppliedBy: "乙",
		EffectiveFrom: ws, EffectiveUntil: we,
	}, "tester")
	if err != nil {
		t.Fatalf("有效期恰好覆盖窗口应允许: %v", err)
	}
	if _, err := s.Measures.Confirm(chainCtx, m.ID, m.Version, "丙", "tester"); err != nil {
		t.Fatal(err)
	}

	// 提前 1 分钟失效：拒绝
	_, err = s.Measures.Add(chainCtx, tk.ID, &domain.Measure{
		SectionID: f.Section2, Type: domain.MeasureIsolation, AppliedBy: "乙",
		EffectiveFrom: ws, EffectiveUntil: we.Add(-time.Minute),
	}, "tester")
	if err == nil {
		t.Fatalf("有效期未覆盖窗口必须拒绝")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeMeasureIncomplete {
		t.Fatalf("期望 MEASURE_INCOMPLETE, 实际 %v", err)
	}

	// 迟到 1 分钟生效：拒绝
	_, err = s.Measures.Add(chainCtx, tk.ID, &domain.Measure{
		SectionID: f.Section2, Type: domain.MeasureIsolation, AppliedBy: "乙",
		EffectiveFrom: ws.Add(time.Minute), EffectiveUntil: we.Add(time.Hour),
	}, "tester")
	if err == nil {
		t.Fatalf("有效期晚于窗口开始必须拒绝")
	}
}

// TestMeasureConfirmIdempotent 已确认措施的重复确认必须失败，并保持首次确认事实不变。
// 同时验证尚未确认的措施仍能正常完成首次确认。
func TestMeasureConfirmIdempotent(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-CI", ws, we)
	if _, err := s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长"); err != nil {
		t.Fatal(err)
	}

	// 未确认的隔离措施：首次确认应成功
	m, err := s.Measures.Add(chainCtx, tk.ID, &domain.Measure{
		SectionID: f.Section1, Type: domain.MeasureIsolation, AppliedBy: "乙",
		EffectiveFrom: ws, EffectiveUntil: we,
	}, "tester")
	if err != nil {
		t.Fatalf("布置措施失败: %v", err)
	}
	firstConfirmedAt := s.Clk.Now()
	confirmed, err := s.Measures.Confirm(chainCtx, m.ID, m.Version, "确认人甲", "tester")
	if err != nil {
		t.Fatalf("首次确认应成功: %v", err)
	}
	if confirmed.ConfirmedBy != "确认人甲" || confirmed.ConfirmedAt == nil ||
		!confirmed.ConfirmedAt.Equal(firstConfirmedAt) || confirmed.Status != domain.MeasureConfirmed {
		t.Fatalf("首次确认事实不正确: by=%s at=%v status=%s",
			confirmed.ConfirmedBy, confirmed.ConfirmedAt, confirmed.Status)
	}
	firstVersion := confirmed.Version

	// 过一段时间另一名确认人再次提交确认：必须失败
	s.Clk.Advance(2 * time.Hour)
	again, err := s.Measures.Confirm(chainCtx, m.ID, firstVersion, "确认人乙", "tester")
	if err == nil {
		t.Fatalf("已确认措施重复确认必须失败, 实际成功: %+v", again)
	}
	de, ok := err.(*domain.Error)
	if !ok {
		t.Fatalf("期望 *domain.Error, 实际 %T: %v", err, err)
	}
	if de.Code != domain.CodeStateIllegal {
		t.Fatalf("期望 STATE_ILLEGAL, 实际 %s", de.Code)
	}

	// 查询结果必须保持首次确认人、确认时间、版本不变
	got, err := s.Repos.Measures.Get(chainCtx, m.ID)
	if err != nil {
		t.Fatalf("读取措施失败: %v", err)
	}
	if got.ConfirmedBy != "确认人甲" {
		t.Fatalf("首次确认人被覆盖: 期望 确认人甲, 实际 %s", got.ConfirmedBy)
	}
	if got.ConfirmedAt == nil || !got.ConfirmedAt.Equal(firstConfirmedAt) {
		t.Fatalf("首次确认时间被覆盖: 期望 %v, 实际 %v", firstConfirmedAt, got.ConfirmedAt)
	}
	if got.Version != firstVersion {
		t.Fatalf("版本号被覆盖: 期望 %d, 实际 %d", firstVersion, got.Version)
	}
	if got.Status != domain.MeasureConfirmed {
		t.Fatalf("状态应保持 confirmed, 实际 %s", got.Status)
	}

	// 尚未确认的措施仍应能正常完成首次确认
	m2, err := s.Measures.Add(chainCtx, tk.ID, &domain.Measure{
		SectionID: f.Section2, Type: domain.MeasureGrounding, AppliedBy: "乙",
		EffectiveFrom: ws, EffectiveUntil: we,
	}, "tester")
	if err != nil {
		t.Fatalf("布置第二项措施失败: %v", err)
	}
	if _, err := s.Measures.Confirm(chainCtx, m2.ID, m2.Version, "确认人甲", "tester"); err != nil {
		t.Fatalf("尚未确认的措施首次确认应成功: %v", err)
	}
}

// TestActivationRequiresMeasures 作业启用前措施必须齐备且确认（事务 T1 完整性）。
func TestActivationRequiresMeasures(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-AM", ws, we)
	tk, _ = s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长")

	// 只布置 S01 的隔离（缺 S02、缺接地、未确认）→ 启用失败且票状态不变
	if _, err := s.Measures.Add(chainCtx, tk.ID, &domain.Measure{
		SectionID: f.Section1, Type: domain.MeasureIsolation, AppliedBy: "乙",
		EffectiveFrom: ws.Add(-time.Minute), EffectiveUntil: we,
	}, "tester"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Batches.Activate(chainCtx, tk.ID, tk.Version, "调度长"); err == nil {
		t.Fatalf("措施不齐备必须启用失败")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeMeasureIncomplete {
		t.Fatalf("期望 MEASURE_INCOMPLETE, 实际 %v", err)
	}
	tk, _ = s.Tickets.Get(chainCtx, tk.ID)
	if tk.Status != domain.TicketApproved {
		t.Fatalf("启用失败后票必须保持 approved, 实际 %s", tk.Status)
	}
}

// TestDeviceCapability 设备能力必须覆盖目标区段。
func TestDeviceCapability(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	// 小能力设备：最大长度 10km < 区段总长 17.5km
	small, err := s.Devices.Create(chainCtx, &domain.Device{
		Code: "DC-S", Name: "小容量装置", DeviceType: "dc",
		VoltageLevel: "500kV", MaxLengthKM: 10, MaxSections: 5,
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk, err := s.Tickets.Create(chainCtx, &domain.Ticket{
		TicketNo: "T-D", LineID: f.LineID, CircuitID: f.CircuitID, DeviceID: small.ID,
		Applicant: "甲", WindowStart: ws, WindowEnd: we,
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	tk, _ = s.Tickets.Submit(chainCtx, tk.ID, tk.Version, "tester")
	tk, _ = s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长")
	addConfirmedMeasures(t, s, f, tk.ID, ws, we)
	if _, err := s.Batches.Activate(chainCtx, tk.ID, tk.Version, "调度长"); err == nil {
		t.Fatalf("设备能力不足必须启用失败")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeCapabilityInsufficient {
		t.Fatalf("期望 CAPABILITY_INSUFFICIENT, 实际 %v", err)
	}
}

// TestReadingTimeOrder 巡检读数时间必须有序。
func TestReadingTimeOrder(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	batch, tk := chainToExecutingBatch(t, s, f)
	_ = tk

	if _, err := s.Batches.AddReading(chainCtx, batch.ID, &domain.Reading{
		SectionID: f.Section1, MeasuredAt: testBase.Add(2 * time.Hour), ThicknessMM: 3, MeasuredBy: "丁",
	}, "tester"); err != nil {
		t.Fatal(err)
	}
	// 时间倒退：拒绝
	if _, err := s.Batches.AddReading(chainCtx, batch.ID, &domain.Reading{
		SectionID: f.Section2, MeasuredAt: testBase.Add(time.Hour), ThicknessMM: 3, MeasuredBy: "丁",
	}, "tester"); err == nil {
		t.Fatalf("读数时间倒退必须拒绝")
	}
	// 区段不属于快照：拒绝
	if _, err := s.Batches.AddReading(chainCtx, batch.ID, &domain.Reading{
		SectionID: 9999, MeasuredAt: testBase.Add(3 * time.Hour), ThicknessMM: 3, MeasuredBy: "丁",
	}, "tester"); err == nil {
		t.Fatalf("非快照区段读数必须拒绝")
	}
}

// chainToExecutingBatch 构造 executing 批次。
func chainToExecutingBatch(t *testing.T, s *stack, f fixture) (*domain.Batch, *domain.Ticket) {
	t.Helper()
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-E"+time.Now().Format("150405.000000"), ws, we)
	var err error
	tk, err = s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}
	addConfirmedMeasures(t, s, f, tk.ID, ws, we)
	tk, err = s.Batches.Activate(chainCtx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}
	batch, err := s.Batches.Seal(chainCtx, tk.ID, tk.Version, "调度长", "")
	if err != nil {
		t.Fatal(err)
	}
	return batch, tk
}
