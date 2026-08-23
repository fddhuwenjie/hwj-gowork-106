package itest

import (
	"testing"

	"icesvc/internal/domain"
)

// TestReviewRollbackOnDuplicatePermit 复电复核在签发许可时遇到重复许可冲突必须完整回滚：
// 复电申请不得变成通过、措施不得释放、票与批次不得部分推进。
//
// 事故链：Review 文档自称"事务 T4...任一失败完整回滚"，但其主体包在普通匿名函数
// 而非 s.r.Tx.InTx 中。SetReviewed（复电申请→released/通过）自动提交后，
// Permits.Create 才因 UNIQUE 冲突失败 → 返回失败却留下"已通过"的复电申请与被释放的措施。
func TestReviewRollbackOnDuplicatePermit(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	batch := chainToSealedBatch(t, s, f)
	rs, err := s.Restorations.Apply(chainCtx, batch.ID, "申请人戊", "", "tester")
	if err != nil {
		t.Fatalf("复电申请失败: %v", err)
	}

	// 预占许可号 'PERMIT-<批次号>'：使 Review 内 Permits.Create 命中 UNIQUE 冲突。
	if _, err := s.Store.DB().Exec(
		`INSERT INTO permits(permit_no, batch_id, ticket_id, issued_by, issued_at, expires_at,
		   status, version, created_at, updated_at)
		 VALUES(?, ?, ?, 'x', datetime('now'), datetime('now'), 'revoked', 1, datetime('now'), datetime('now'))`,
		"PERMIT-"+batch.BatchNo, batch.ID, batch.TicketID); err != nil {
		t.Fatalf("预占许可号失败: %v", err)
	}

	// 复核通过，但签发许可必然冲突 → 必须整体失败
	if _, err := s.Restorations.Review(chainCtx, rs.ID, rs.Version, "复核人己", true, "", "tester"); err == nil {
		t.Fatalf("重复许可冲突必须导致复核失败")
	}

	// 回滚校验：所有关联实体要么一起成功要么都不变化
	rs2, _ := s.Repos.Restorations.Get(chainCtx, rs.ID)
	if rs2.Status != domain.RestorationApplied {
		t.Fatalf("复核失败后申请必须保持 applied, 实际 %s", rs2.Status)
	}
	if rs2.Reviewer != "" || rs2.Decision != "" {
		t.Fatalf("复核失败后不得写入复核人/结论, 实际 reviewer=%q decision=%q", rs2.Reviewer, rs2.Decision)
	}
	if rs2.ReleasedAt != nil {
		t.Fatalf("复核失败后不得记录复电放行时间")
	}
	if rs2.Version != rs.Version {
		t.Fatalf("复核失败后版本不得递增, 期望 %d 实际 %d", rs.Version, rs2.Version)
	}

	// 不得存在重复的有效许可（仅预占的那条 revoked 行）
	permit, _ := s.Repos.Permits.GetByBatch(chainCtx, batch.ID)
	if permit != nil && permit.Status != domain.PermitRevoked {
		t.Fatalf("复核失败后不得新增签发许可, 实际 %s", permit.Status)
	}

	// 措施必须保持 confirmed，不得被释放
	measures, _ := s.Measures.ListByTicket(chainCtx, batch.TicketID)
	for _, m := range measures {
		if m.Status != domain.MeasureConfirmed {
			t.Fatalf("复核失败后措施必须保持 confirmed, 实际 %s", m.Status)
		}
	}

	// 票仍 sealed、批次仍 sealed，不得部分推进到 closed/completed
	tk, _ := s.Tickets.Get(chainCtx, batch.TicketID)
	if tk.Status != domain.TicketSealed {
		t.Fatalf("复核失败后票必须保持 sealed, 实际 %s", tk.Status)
	}
	b, _ := s.Batches.Get(chainCtx, batch.ID)
	if b.Status != domain.BatchSealed {
		t.Fatalf("复核失败后批次必须保持 sealed, 实际 %s", b.Status)
	}
}
