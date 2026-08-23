package itest

import (
	"testing"
	"time"

	"icesvc/internal/domain"
)

func TestMeasureConfirmationIsImmutable(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	tk := makeTicket(t, s, f, "T-CONFIRM-IMMUTABLE", testBase.Add(time.Hour), testBase.Add(4*time.Hour))
	tk, err := s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.Measures.Add(chainCtx, tk.ID, &domain.Measure{
		SectionID: f.Section1, Type: domain.MeasureIsolation, AppliedBy: "运维甲",
		EffectiveFrom: testBase, EffectiveUntil: testBase.Add(5 * time.Hour),
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.Measures.Confirm(chainCtx, m.ID, m.Version, "确认人乙", "tester")
	if err != nil {
		t.Fatal(err)
	}
	firstAt := *first.ConfirmedAt
	s.Clk.Advance(time.Hour)
	if _, err := s.Measures.Confirm(chainCtx, first.ID, first.Version, "确认人丙", "tester"); err == nil {
		t.Fatalf("已确认措施不得被再次确认并覆盖首次确认事实")
	}
	got, err := s.Repos.Measures.Get(chainCtx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ConfirmedBy != "确认人乙" || got.ConfirmedAt == nil || !got.ConfirmedAt.Equal(firstAt) {
		t.Fatalf("首次确认事实被覆盖: %+v", got)
	}
	if got.Version != first.Version || got.Status != domain.MeasureConfirmed {
		t.Fatalf("拒绝二次确认后状态或版本发生变化: %+v", got)
	}
}

func TestMeasureInitialConfirmationControl(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	tk := makeTicket(t, s, f, "T-CONFIRM-CONTROL", testBase.Add(time.Hour), testBase.Add(4*time.Hour))
	tk, err := s.Tickets.Approve(chainCtx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.Measures.Add(chainCtx, tk.ID, &domain.Measure{
		SectionID: f.Section1, Type: domain.MeasureGrounding, AppliedBy: "运维甲",
		EffectiveFrom: testBase, EffectiveUntil: testBase.Add(5 * time.Hour),
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Measures.Confirm(chainCtx, m.ID, m.Version, "确认人乙", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.MeasureConfirmed || got.ConfirmedBy != "确认人乙" || got.ConfirmedAt == nil {
		t.Fatalf("首次确认结果异常: %+v", got)
	}
}
