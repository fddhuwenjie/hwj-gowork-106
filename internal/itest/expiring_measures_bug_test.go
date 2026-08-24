package itest

import (
	"testing"
	"time"
)

// TestExpiringMeasuresFilterAndRemaining 复现并锁定隔离措施即将失效清单的两个缺陷：
//  1. 清单只应包含已进入隔离/执行流程（isolated/executing/sealed）且尚未释放的措施，
//     不应纳入票仅 approved（尚未进入隔离阶段）的措施。
//  2. remaining_hours 应为「当前时间到失效时刻」的剩余小时数，而非「自生效时刻以来」的已过小时数。
//
// 场景对应报告：一张有效措施距失效还有 2 小时，却被显示为 1.5 小时；
// 以及尚未进入隔离阶段的作业票的措施被错误纳入清单。
func TestExpiringMeasuresFilterAndRemaining(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	// now = testBase + 4h；后续措施失效时刻相对 now 标定。
	now := testBase.Add(4 * time.Hour)

	// 票 A：仅审批通过（approved），尚未进入隔离阶段；其措施不应出现在临期清单。
	// 窗口 [testBase+7h, testBase+8h)，与 B 不重叠，避免窗口冲突；effective_until <= now+4h（落入查询阈值）。
	wsA, weA := testBase.Add(7*time.Hour), testBase.Add(8*time.Hour)
	tkA := makeTicket(t, s, f, "T-APPROVED", wsA, weA)
	if tk, err := s.Tickets.Approve(chainCtx, tkA.ID, tkA.Version, "调度长"); err != nil || tk == nil {
		t.Fatalf("票 A 审批失败: %v", err)
	} else {
		tkA = tk
	}
	addConfirmedMeasures(t, s, f, tkA.ID, wsA, weA)

	// 票 B：进入隔离阶段（isolated），其措施应出现在临期清单。
	// 窗口 [testBase+2.5h, testBase+6h)；措施 effective [testBase+2.5h, testBase+6h)。
	// now=testBase+4h → 距失效还有 2 小时；自生效起已过 1.5 小时（对应报告中的 2.0 vs 1.5）。
	wsB, weB := testBase.Add(5*time.Hour/2), testBase.Add(6*time.Hour)
	tkB := makeTicket(t, s, f, "T-ISOLATED", wsB, weB)
	if tk, err := s.Tickets.Approve(chainCtx, tkB.ID, tkB.Version, "调度长"); err != nil || tk == nil {
		t.Fatalf("票 B 审批失败: %v", err)
	} else {
		tkB = tk
	}
	addConfirmedMeasures(t, s, f, tkB.ID, wsB, weB)
	if _, err := s.Batches.Activate(chainCtx, tkB.ID, tkB.Version, "调度长"); err != nil {
		t.Fatalf("作业启用失败: %v", err)
	}

	s.Clk.Set(now)
	items, err := s.Queries.ExpiringMeasures(chainCtx, 4)
	if err != nil {
		t.Fatal(err)
	}

	// 缺陷 1：approved 票的措施不应入清单，仅 isolated 票的 4 条措施应入清单。
	for _, it := range items {
		if it.Measure.TicketID == tkA.ID {
			t.Fatalf("尚未进入隔离阶段的作业票（approved）措施不应出现在临期清单: ticket_no=%s", it.TicketNo)
		}
	}
	if len(items) != 4 {
		t.Fatalf("期望仅 isolated 票的 4 条临期措施, 实际 %d（approved 票措施被错误纳入）", len(items))
	}

	// 缺陷 2：剩余小时数应为 now 到失效时刻 weB，即 2 小时；而非自生效时刻 wsB 以来的 1.5 小时。
	for _, it := range items {
		if it.TicketNo != tkB.TicketNo {
			continue
		}
		const want = 2.0
		if absFloat(it.RemainingHours-want) > 1e-9 {
			t.Fatalf("remaining_hours 应为到失效时刻的剩余小时数 %.1f, 实际 %.4f（疑似按自生效时刻计算）",
				want, it.RemainingHours)
		}
	}

	// 较窄时间窗口的正常过滤仍应保留：1 小时阈值内查不到（B 距失效还有 2 小时）。
	narrow, err := s.Queries.ExpiringMeasures(chainCtx, 1)
	if err != nil || len(narrow) != 0 {
		t.Fatalf("1 小时阈值内应无措施, 实际 %d", len(narrow))
	}
}

func absFloat(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
