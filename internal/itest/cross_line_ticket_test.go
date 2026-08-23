package itest

import (
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestCrossLineTicketRejected 复现并守护“跨线路组合”不变量：
// 作业票按线路 A 申报却选择线路 B 的回路时，必须在申报阶段被拒绝，
// 而非被静默接受并继续审批，进而在后续窗口校核中暴露线路/回路对不上。
func TestCrossLineTicketRejected(t *testing.T) {
	s := newStack(t)
	ctx := chainCtx

	// 线路 A：完整拓扑与回路
	f := s.setupFixture(t)

	// 线路 B：一条独立线路与回路（区段、回路均归属 B）
	lineB, err := s.Lines.Create(ctx, &domain.Line{
		Code: "L500-B", Name: "500kV乙线", VoltageLevel: "500kV", Region: "华北",
	}, "tester")
	if err != nil {
		t.Fatalf("建档线路B失败: %v", err)
	}
	secB1, err := s.Topology.AddSection(ctx, lineB.ID, &domain.Section{
		Code: "SB1", SeqNo: 1, StartTower: "B001", EndTower: "B020", LengthKM: 7.5,
	}, "tester")
	if err != nil {
		t.Fatalf("建档线路B区段失败: %v", err)
	}
	circuitB, err := s.Topology.CreateCircuit(ctx, lineB.ID, &domain.Circuit{
		Code: "CB1", Name: "乙线一回", SectionIDs: []int64{secB1.ID},
	}, "tester")
	if err != nil {
		t.Fatalf("建档线路B回路失败: %v", err)
	}

	// 故障场景：申报线路 A 的票，却选了线路 B 的回路。
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk, err := s.Tickets.Create(ctx, &domain.Ticket{
		TicketNo: "T-CROSS-001", LineID: f.LineID, CircuitID: circuitB.ID, DeviceID: f.DeviceID,
		Applicant: "调度员甲", WindowStart: ws, WindowEnd: we,
	}, "tester")

	if err == nil {
		// 旧缺陷：申报被接受。进一步确认系统会继续审批，且落库的 line_id 被静默改写。
		tk, err = s.Tickets.Submit(ctx, tk.ID, tk.Version, "tester")
		if err != nil {
			t.Fatalf("跨线路票竟被申报成功，提交又失败: %v", err)
		}
		if _, err := s.Tickets.Approve(ctx, tk.ID, tk.Version, "调度长"); err != nil {
			t.Fatalf("跨线路票竟被申报+提交，审批失败: %v", err)
		}
		// 落库后线路/回路对不上：line_id 被静默改写为回路所属线路 B。
		got, _ := s.Tickets.Get(ctx, tk.ID)
		if got.LineID == f.LineID {
			t.Fatalf("跨线路组合必须在申报阶段被拒绝，实际：票 line_id 保持为线路A且已通过审批")
		}
		t.Fatalf("跨线路组合必须在申报阶段被拒绝，实际：票被接受且 line_id 被静默改写为线路B(%d)", got.LineID)
	}

	// 期望：申报即被拒（与 CreateCircuit“区段不属于线路”同一约定：CodeValidation）。
	de, ok := err.(*domain.Error)
	if !ok {
		t.Fatalf("期望 *domain.Error，实际 %T: %v", err, err)
	}
	if de.Code != domain.CodeValidation {
		t.Fatalf("期望错误码 VALIDATION，实际 %s: %s", de.Code, de.Message)
	}

	// 被拒后不得落库：按线路、按回路都查不到这张票。
	if items, _ := s.Tickets.List(ctx, f.LineID, "", 0, 10); len(items) != 0 {
		t.Fatalf("跨线路票被拒后不应按线路A落库，实际 %d 条", len(items))
	}
}
