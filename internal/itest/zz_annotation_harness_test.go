package itest

import (
	"context"
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestPermitExpiryPreservesRevokedAndFuturePermits verifies both lifecycle and
// time-window eligibility across repeated expiration sweeps.
func TestPermitExpiryPreservesRevokedAndFuturePermits(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	now := s.Clk.Now()
	f := s.setupFixture(t)

	first := chainToSealedBatch(t, s, f)
	firstReview, err := s.Restorations.Apply(ctx, first.ID, "申请人甲", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	firstResult, err := s.Restorations.Review(ctx, firstReview.ID, firstReview.Version, "复核人甲", true, "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := s.Permits.Revoke(ctx, firstResult.Permit.ID, firstResult.Permit.Version, "调度长", "现场撤销")
	if err != nil {
		t.Fatal(err)
	}

	second := chainToSealedBatch(t, s, f)
	secondReview, err := s.Restorations.Apply(ctx, second.ID, "申请人乙", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	secondResult, err := s.Restorations.Review(ctx, secondReview.ID, secondReview.Version, "复核人乙", true, "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	future := secondResult.Permit
	if _, err := s.Store.DB().ExecContext(ctx, `UPDATE permits SET expires_at=? WHERE id=?`, now.Add(-time.Hour).Format(time.RFC3339), revoked.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.DB().ExecContext(ctx, `UPDATE permits SET expires_at=? WHERE id=?`, now.Add(12*time.Hour).Format(time.RFC3339), future.ID); err != nil {
		t.Fatal(err)
	}

	if n, err := s.Permits.ExpireDue(ctx); err != nil || n != 0 {
		t.Fatalf("首次扫描不应处理已撤销或尚未到期许可: n=%d err=%v", n, err)
	}
	gotRevoked, _ := s.Repos.Permits.Get(ctx, revoked.ID)
	gotFuture, _ := s.Repos.Permits.Get(ctx, future.ID)
	if gotRevoked.Status != domain.PermitRevoked || gotRevoked.RevokeReason != "现场撤销" {
		t.Fatalf("撤销状态和原因必须保留: %+v", gotRevoked)
	}
	if gotFuture.Status != domain.PermitIssued {
		t.Fatalf("未到期许可必须保持 issued: %+v", gotFuture)
	}

	s.Clk.Advance(13 * time.Hour)
	if n, err := s.Permits.ExpireDue(ctx); err != nil || n != 1 {
		t.Fatalf("越过到期点后只应处理 issued 许可: n=%d err=%v", n, err)
	}
	gotRevoked, _ = s.Repos.Permits.Get(ctx, revoked.ID)
	gotFuture, _ = s.Repos.Permits.Get(ctx, future.ID)
	if gotRevoked.Status != domain.PermitRevoked || gotFuture.Status != domain.PermitExpired {
		t.Fatalf("重复扫描后的许可状态错误: revoked=%s future=%s", gotRevoked.Status, gotFuture.Status)
	}
}
