package itest

import (
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestDeviceConflictRepro 复现设备冲突查询的失败：
//  - 仅保存两张未提交的草稿票、窗口互不重叠，查询却返回冲突；
//  - 反向：两张已审批票窗口真的重叠、同设备不同回路，查询应报告 1 组。
func TestDeviceConflictRepro(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ctx := chainCtx

	// 草稿 A: [10:00,12:00)、草稿 B: [12:00,14:00) —— 首尾相接，左闭右开不重叠
	if _, err := s.Tickets.Create(ctx, &domain.Ticket{
		TicketNo: "DRAFT-A", LineID: f.LineID, CircuitID: f.CircuitID, DeviceID: f.DeviceID,
		Applicant: "调度员甲", WindowStart: testBase.Add(2 * time.Hour), WindowEnd: testBase.Add(4 * time.Hour),
	}, "tester"); err != nil {
		t.Fatalf("申报草稿 A 失败: %v", err)
	}
	if _, err := s.Tickets.Create(ctx, &domain.Ticket{
		TicketNo: "DRAFT-B", LineID: f.LineID, CircuitID: f.CircuitID, DeviceID: f.DeviceID,
		Applicant: "调度员乙", WindowStart: testBase.Add(4 * time.Hour), WindowEnd: testBase.Add(6 * time.Hour),
	}, "tester"); err != nil {
		t.Fatalf("申报草稿 B 失败: %v", err)
	}

	// 查询区间覆盖两张草稿窗口
	from, to := testBase, testBase.Add(8*time.Hour)
	items, err := s.Queries.DeviceConflicts(ctx, from, to)
	if err != nil {
		t.Fatalf("设备冲突查询失败: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("两张互不重叠的草稿票不应产生冲突，实际返回 %d 组: %+v", len(items), items)
	}
}

// TestDeviceConflictOverlapApproved 两张已审批票窗口真的重叠、同设备不同（不相邻）回路，
// 查询应报告恰好 1 组冲突；非重叠的已审批票不应进入结果。
func TestDeviceConflictOverlapApproved(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ctx := chainCtx

	// 增设不相邻区段 S05 与回路 C3，使两张票可分别审批通过且同设备
	sec5, err := s.Topology.AddSection(ctx, f.LineID, &domain.Section{
		Code: "S05", SeqNo: 5, StartTower: "T080", EndTower: "T099", LengthKM: 6,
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

	// A（回路 C1）: [10:00,12:00) 审批通过
	a := makeTicket(t, s, f, "APPR-A", testBase.Add(2*time.Hour), testBase.Add(4*time.Hour))
	if _, err := s.Tickets.Approve(ctx, a.ID, a.Version, "调度长"); err != nil {
		t.Fatalf("A 审批失败: %v", err)
	}
	// B（回路 C3，与 C1 不相邻）: [11:00,13:00) 与 A 重叠，同设备 → 设备冲突
	b := makeTicketOn(t, s, f, "APPR-B", c3.ID, testBase.Add(3*time.Hour), testBase.Add(5*time.Hour))
	if _, err := s.Tickets.Approve(ctx, b.ID, b.Version, "调度长"); err != nil {
		t.Fatalf("B 审批失败: %v", err)
	}
	// C（回路 C3）: [13:00,15:00) 与 A/B 均不重叠 → 不应进入结果
	c := makeTicketOn(t, s, f, "APPR-C", c3.ID, testBase.Add(5*time.Hour), testBase.Add(7*time.Hour))
	if _, err := s.Tickets.Approve(ctx, c.ID, c.Version, "调度长"); err != nil {
		t.Fatalf("C 审批失败: %v", err)
	}

	from, to := testBase, testBase.Add(8*time.Hour)
	items, err := s.Queries.DeviceConflicts(ctx, from, to)
	if err != nil {
		t.Fatalf("设备冲突查询失败: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("应仅 A/B 一组重叠冲突，实际 %d 组: %+v", len(items), items)
	}
}

// makeTicketOn 在指定回路上创建并提交一张票。
func makeTicketOn(t *testing.T, s *stack, f fixture, no string, circuitID int64, ws, we time.Time) *domain.Ticket {
	t.Helper()
	tk, err := s.Tickets.Create(chainCtx, &domain.Ticket{
		TicketNo: no, LineID: f.LineID, CircuitID: circuitID, DeviceID: f.DeviceID,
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
