package itest

import (
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestMeasureCrossEntitySectionRepro 复现跨实体措施问题：
// 同线路另一回路 C2 覆盖区段 S03（不属于本票回路 C1 的区段 S01/S02），
// 对本票布置指向 S03 的措施——本应拒绝，但布置操作照单全收并在后续启用校验时
// 造成覆盖关系混乱。措施只能绑定本票回路（快照）的区段。
func TestMeasureCrossEntitySectionRepro(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ctx := chainCtx

	// 同线路新增区段 S03（与本票回路 C1 的区段不相邻，独立区段）
	sec3, err := s.Topology.AddSection(ctx, f.LineID, &domain.Section{
		Code: "S03", SeqNo: 3, StartTower: "T041", EndTower: "T060", LengthKM: 7,
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	// 回路 C2 仅覆盖 S03，与 C1（覆盖 S01/S02）同线路不同回路
	c2, err := s.Topology.CreateCircuit(ctx, f.LineID, &domain.Circuit{
		Code: "C2", Name: "二回", SectionIDs: []int64{sec3.ID},
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}

	// 本票回路为 C1，窗口与有效期合法
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-X1", ws, we)
	if _, err := s.Tickets.Approve(ctx, tk.ID, tk.Version, "调度长"); err != nil {
		t.Fatal(err)
	}

	// 企图为本票布置指向 C2 区段 S03 的措施（跨实体）
	_, err = s.Measures.Add(ctx, tk.ID, &domain.Measure{
		SectionID: sec3.ID, Type: domain.MeasureIsolation, AppliedBy: "乙",
		EffectiveFrom: ws, EffectiveUntil: we,
	}, "tester")
	if err == nil {
		t.Fatalf("措施区段不属于本票回路必须拒绝，当前被错误接受（跨实体问题）")
	}
	if de, ok := err.(*domain.Error); !ok {
		t.Fatalf("期望 *domain.Error, 实际 %T: %v", err, err)
	} else if de.Code != domain.CodeValidation {
		t.Fatalf("期望 VALIDATION, 实际 %s: %v", de.Code, err)
	}

	// 错误措施不得落库：本票不应存在指向 S03 的措施
	measures, err := s.Measures.ListByTicket(ctx, tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range measures {
		if m.SectionID == sec3.ID {
			t.Fatalf("错误措施（跨回路区段）被保存: measure id=%d section=%d", m.ID, m.SectionID)
		}
	}
	// 确保未误伤合法回路 c2 的存在性断言不在此处（仅复现本票绑定关系）
	_ = c2
}
