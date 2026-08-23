package itest

import (
    "testing"
    "time"

    "icesvc/internal/domain"
)

func TestApprovedTicketCanCancel(t *testing.T) {
    s := newStack(t)
    f := s.setupFixture(t)
    ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
    ticket := makeTicket(t, s, f, "T-CANCEL-APPROVED", ws, we)
    approved, err := s.Tickets.Approve(chainCtx, ticket.ID, ticket.Version, "调度长")
    if err != nil {
        t.Fatalf("审批失败: %v", err)
    }
    cancelled, err := s.Tickets.Cancel(chainCtx, approved.ID, approved.Version, "调度长", "窗口取消")
    if err != nil {
        t.Fatalf("审批后撤销应成功: %v", err)
    }
    if cancelled.Status != domain.TicketCancelled {
        t.Fatalf("撤销后状态应为 cancelled，实际 %s", cancelled.Status)
    }
    current, err := s.Tickets.Get(chainCtx, approved.ID)
    if err != nil {
        t.Fatal(err)
    }
    if current.Status != domain.TicketCancelled || current.Version != approved.Version+1 {
        t.Fatalf("撤销后的票据版本或状态错误: %+v", current)
    }
}

