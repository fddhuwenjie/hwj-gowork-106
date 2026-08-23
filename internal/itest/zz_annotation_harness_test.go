package itest

import (
	"context"
	"math"
	"testing"

	"icesvc/internal/domain"
)

// TestExpiringMeasuresReturnsOnlyActiveWorkWithCorrectRemainingTime verifies
// state scoping and the derived remaining-hours value in the same query.
func TestExpiringMeasuresReturnsOnlyActiveWorkWithCorrectRemainingTime(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ctx := context.Background()

	completed := chainToSealedBatch(t, s, f)
	rs, err := s.Restorations.Apply(ctx, completed.ID, "申请人", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restorations.Review(ctx, rs.ID, rs.Version, "复核人", true, "", "tester"); err != nil {
		t.Fatal(err)
	}
	active, _ := chainToExecutingBatch(t, s, f)

	items, err := s.Queries.ExpiringMeasures(ctx, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 4 {
		t.Fatalf("查询应只返回当前执行票的四条已确认措施, got=%d items=%+v", len(items), items)
	}
	for _, item := range items {
		if item.Measure.Status != domain.MeasureConfirmed {
			t.Fatalf("已释放历史措施不得进入结果: %+v", item.Measure)
		}
		if item.Measure.TicketID != active.TicketID {
			t.Fatalf("结果混入已关闭票的历史措施: %+v", item.Measure)
		}
		if math.Abs(item.RemainingHours-4) > 0.001 {
			t.Fatalf("剩余小时应由 effective_until 计算, got=%f", item.RemainingHours)
		}
	}
}
