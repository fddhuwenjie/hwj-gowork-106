package itest

import (
	"math"
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestExpiringMeasuresAfterRestoration 复电完成后查询即将失效措施清单：
// 历史已释放措施不得混入当前执行票，剩余小时须按有效截止时间（非负）计算。
func TestExpiringMeasuresAfterRestoration(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	// 1. 历史作业：完整链路至复电放行，措施全部 released、票 closed。
	histBatch := chainToSealedBatch(t, s, f)
	histTicket, err := s.Tickets.Get(chainCtx, histBatch.TicketID)
	if err != nil {
		t.Fatalf("读取历史票失败: %v", err)
	}
	rs, err := s.Restorations.Apply(chainCtx, histBatch.ID, "申请人戊", "exp-apply-1", "tester")
	if err != nil {
		t.Fatalf("复电申请失败: %v", err)
	}
	if _, err := s.Restorations.Review(chainCtx, rs.ID, rs.Version, "复核人己", true, "", "tester"); err != nil {
		t.Fatalf("复电复核失败: %v", err)
	}
	histMeasures, _ := s.Measures.ListByTicket(chainCtx, histTicket.ID)
	for _, m := range histMeasures {
		if m.Status != domain.MeasureReleased {
			t.Fatalf("历史措施期望 released, 实际 %s", m.Status)
		}
	}

	// 2. 当前活动作业：审批通过、布置并确认覆盖窗口的措施（即将失效）。
	now := testBase.Add(4*time.Hour + 30*time.Minute) // 查询时刻
	s.Clk.Set(now)
	curWS := testBase.Add(4*time.Hour + 15*time.Minute)
	curWE := testBase.Add(4*time.Hour + 45*time.Minute)
	curTK := makeTicket(t, s, f, "T-CUR", curWS, curWE)
	curTK, _ = s.Tickets.Approve(chainCtx, curTK.ID, curTK.Version, "调度长")
	// 措施有效期 [testBase+4h, testBase+5h]，覆盖当前窗口，且截止点在查询时刻之后 30 分钟。
	addConfirmedMeasures(t, s, f, curTK.ID, testBase.Add(4*time.Hour), testBase.Add(5*time.Hour))

	// 3. 查询：within=4 → before = now+4h，历史与当前措施的有效截止均在窗口内。
	items, err := s.Queries.ExpiringMeasures(chainCtx, 4)
	if err != nil {
		t.Fatalf("查询即将失效措施失败: %v", err)
	}

	// 期望：仅当前活动作业的 4 条未释放措施，历史已释放措施不得串入。
	if len(items) != 4 {
		t.Fatalf("期望 4 条当前未释放措施, 实际 %d（历史已释放措施串入）", len(items))
	}
	for _, it := range items {
		if it.Measure.Status == domain.MeasureReleased {
			t.Fatalf("已释放措施不得出现在即将失效清单: ticket=%s", it.TicketNo)
		}
		if it.TicketNo == histTicket.TicketNo {
			t.Fatalf("历史作业票 %s 的措施不得串入当前清单", histTicket.TicketNo)
		}
		// 剩余小时须按有效截止时间计算，不得为负。
		if it.RemainingHours < 0 {
			t.Fatalf("剩余小时不得为负, 实际 %v（按生效起点计算的旧缺陷）", it.RemainingHours)
		}
		// 当前措施有效截止 testBase+5h，查询时刻 testBase+4h30m → 剩余 0.5 小时。
		if math.Abs(it.RemainingHours-0.5) > 1e-6 {
			t.Fatalf("剩余小时期望 0.5, 实际 %v", it.RemainingHours)
		}
	}
}
