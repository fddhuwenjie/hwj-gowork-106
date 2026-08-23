package itest

import (
    "testing"
    "time"
)

func TestDeviceConflictQueryExcludesInactiveAndDisjointTickets(t *testing.T) {
    s := newStack(t)
    f := s.setupFixture(t)
    a := makeTicket(t, s, f, "T-CONFLICT-A", testBase.Add(time.Hour), testBase.Add(4*time.Hour))
    b := makeTicket(t, s, f, "T-CONFLICT-B", testBase.Add(2*time.Hour), testBase.Add(5*time.Hour))
    c := makeTicket(t, s, f, "T-CONFLICT-C", testBase.Add(6*time.Hour), testBase.Add(7*time.Hour))
    if _, err := s.Tickets.Cancel(chainCtx, c.ID, c.Version, "调度员", "计划取消"); err != nil { t.Fatal(err) }
    items, err := s.Queries.DeviceConflicts(chainCtx, testBase, testBase.Add(8*time.Hour))
    if err != nil { t.Fatal(err) }
    if len(items) != 1 { t.Fatalf("只应返回一对真实冲突，实际 %+v", items) }
    got := items[0]
    if !((got.TicketAID == a.ID && got.TicketBID == b.ID) || (got.TicketAID == b.ID && got.TicketBID == a.ID)) {
        t.Fatalf("冲突票对应为 A/B，实际 %+v", got)
    }
}
