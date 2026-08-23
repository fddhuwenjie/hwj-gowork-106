package itest

import (
	"context"
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestBatchSealRollsBackPartialSnapshot verifies that a late section write
// failure leaves neither a batch header nor partial snapshot membership.
func TestBatchSealRollsBackPartialSnapshot(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ctx := context.Background()
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	ticket := makeTicket(t, s, f, "T-SEAL-ROLLBACK", ws, we)
	var err error
	ticket, err = s.Tickets.Approve(ctx, ticket.ID, ticket.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}
	addConfirmedMeasures(t, s, f, ticket.ID, ws, we)
	ticket, err = s.Batches.Activate(ctx, ticket.ID, ticket.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.Store.DB().ExecContext(ctx, `
		CREATE TRIGGER fail_second_batch_section
		BEFORE INSERT ON batch_sections
		WHEN NEW.section_id = `+itoa(f.Section2)+`
		BEGIN SELECT RAISE(ABORT, 'forced second section failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Batches.Seal(ctx, ticket.ID, ticket.Version, "调度长", "seal-rollback"); err == nil {
		t.Fatalf("第二个快照区段写入失败时 Seal 必须返回错误")
	}
	var batches, sections int
	if err := s.Store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM batches WHERE ticket_id=?`, ticket.ID).Scan(&batches); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM batch_sections`).Scan(&sections); err != nil {
		t.Fatal(err)
	}
	current, err := s.Tickets.Get(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}
	if batches != 0 || sections != 0 || current.Status != domain.TicketIsolated {
		t.Fatalf("失败封存必须完整回滚: batches=%d sections=%d ticket=%s", batches, sections, current.Status)
	}

	if _, err := s.Store.DB().ExecContext(ctx, `DROP TRIGGER fail_second_batch_section`); err != nil {
		t.Fatal(err)
	}
	sealed, err := s.Batches.Seal(ctx, ticket.ID, current.Version, "调度长", "seal-retry")
	if err != nil {
		t.Fatalf("解除故障后同一业务应可正常封存: %v", err)
	}
	ids, err := s.Repos.Batches.SectionIDs(ctx, sealed.ID)
	if err != nil || len(ids) != 2 {
		t.Fatalf("成功封存应包含两个区段: ids=%v err=%v", ids, err)
	}
}

func itoa(v int64) string {
	const digits = "0123456789"
	if v == 0 {
		return "0"
	}
	buf := [20]byte{}
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = digits[v%10]
		v /= 10
	}
	return string(buf[i:])
}
