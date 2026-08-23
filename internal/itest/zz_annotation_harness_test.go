package itest

import (
    "testing"
    "time"

    "icesvc/internal/domain"
)

func TestPermitExpiresAtExactBoundary(t *testing.T) {
    s := newStack(t)
    f := s.setupFixture(t)
    batch := chainToSealedBatch(t, s, f)
    rs, err := s.Restorations.Apply(chainCtx, batch.ID, "申请人甲", "expiry-boundary", "tester")
    if err != nil { t.Fatal(err) }
    result, err := s.Restorations.Review(chainCtx, rs.ID, rs.Version, "复核人乙", true, "", "tester")
    if err != nil { t.Fatal(err) }
    s.Clk.Advance(24 * time.Hour)
    n, err := s.Permits.ExpireDue(chainCtx)
    if err != nil { t.Fatal(err) }
    if n != 1 { t.Fatalf("到期边界应处理 1 条许可，实际 %d", n) }
    permit, err := s.Repos.Permits.Get(chainCtx, result.Permit.ID)
    if err != nil { t.Fatal(err) }
    if permit.Status != domain.PermitExpired { t.Fatalf("到期边界状态应为 expired，实际 %s", permit.Status) }
}
