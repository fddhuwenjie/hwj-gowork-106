package itest

import (
	"math"
	"testing"
	"time"
)

func TestExpiringMeasuresExcludeUnactivatedAndUseTimeToExpiry(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	active := makeTicket(t, s, f, "T-EXP-ACTIVE", testBase.Add(time.Hour), testBase.Add(4*time.Hour))
	active, err := s.Tickets.Approve(chainCtx, active.ID, active.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}
	addConfirmedMeasures(t, s, f, active.ID, testBase.Add(30*time.Minute), testBase.Add(4*time.Hour))
	if _, err := s.Batches.Activate(chainCtx, active.ID, active.Version, "调度长"); err != nil {
		t.Fatal(err)
	}

	pending := makeTicket(t, s, f, "T-EXP-PENDING", testBase.Add(4*time.Hour), testBase.Add(6*time.Hour))
	pending, err = s.Tickets.Approve(chainCtx, pending.ID, pending.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}
	addConfirmedMeasures(t, s, f, pending.ID, testBase.Add(3*time.Hour), testBase.Add(6*time.Hour))

	s.Clk.Set(testBase.Add(2 * time.Hour))
	items, err := s.Queries.ExpiringMeasures(chainCtx, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 4 {
		t.Errorf("即将失效清单只应包含已进入隔离阶段的四项措施, got=%d", len(items))
	}
	for _, item := range items {
		if item.TicketNo != active.TicketNo {
			t.Errorf("未启用作业票的措施不应进入清单: %+v", item)
			continue
		}
		if math.Abs(item.RemainingHours-2) > 0.001 {
			t.Errorf("remaining_hours 应表示距失效还剩两小时, got=%v", item.RemainingHours)
		}
	}
}

func TestExpiringMeasuresNarrowWindowControl(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ticket := makeTicket(t, s, f, "T-EXP-CONTROL", testBase.Add(time.Hour), testBase.Add(4*time.Hour))
	ticket, err := s.Tickets.Approve(chainCtx, ticket.ID, ticket.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}
	addConfirmedMeasures(t, s, f, ticket.ID, testBase.Add(30*time.Minute), testBase.Add(4*time.Hour))
	if _, err := s.Batches.Activate(chainCtx, ticket.ID, ticket.Version, "调度长"); err != nil {
		t.Fatal(err)
	}
	s.Clk.Set(testBase.Add(2 * time.Hour))
	items, err := s.Queries.ExpiringMeasures(chainCtx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("一小时窗口不应包含两小时后失效的措施, got=%d", len(items))
	}
}
