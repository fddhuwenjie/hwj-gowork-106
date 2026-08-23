package itest

import (
	"testing"

	"icesvc/internal/domain"
)

// TestRuleVersionRollback 复现风险规则版本回切失败：
// v1 启用 → 新建并启用 v2（v1 被置为 disabled）→ 回切 v1 失败。
// 预期：被替换的历史版本应允许重新启用，且回切后全库仅一个启用版本。
func TestRuleVersionRollback(t *testing.T) {
	s := newStack(t)
	ctx := chainCtx

	// v1：创建并启用
	v1, err := s.Rules.Create(ctx, &domain.RuleVersion{
		VersionNo: "v1", WarnThicknessMM: 10, AlarmThicknessMM: 20,
		GrowthRateMMPerH: 2, MaxWindMS: 15, SafeThicknessMM: 5, CreatedBy: "值班",
	}, "值班")
	if err != nil {
		t.Fatalf("创建 v1 失败: %v", err)
	}
	if _, err := s.Rules.Enable(ctx, v1.ID, "值班"); err != nil {
		t.Fatalf("启用 v1 失败: %v", err)
	}

	// v2：创建并启用（v1 应被自动停用）
	v2, err := s.Rules.Create(ctx, &domain.RuleVersion{
		VersionNo: "v2", WarnThicknessMM: 8, AlarmThicknessMM: 18,
		GrowthRateMMPerH: 2, MaxWindMS: 15, SafeThicknessMM: 4, CreatedBy: "值班",
	}, "值班")
	if err != nil {
		t.Fatalf("创建 v2 失败: %v", err)
	}
	if _, err := s.Rules.Enable(ctx, v2.ID, "值班"); err != nil {
		t.Fatalf("启用 v2 失败: %v", err)
	}

	// 切换后：v2 启用、v1 停用、全库唯一启用
	enabled, err := s.Rules.Enabled(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if enabled.ID != v2.ID {
		t.Fatalf("启用版本应为 v2, 实际 id=%d", enabled.ID)
	}
	v1After, _ := s.Repos.Rules.Get(ctx, v1.ID)
	if v1After.Status != domain.RuleDisabled {
		t.Fatalf("v1 应被停用, 实际 %s", v1After.Status)
	}

	// 回切 v1：被替换的历史版本应允许重新启用
	v1Reenabled, err := s.Rules.Enable(ctx, v1.ID, "值班")
	if err != nil {
		t.Fatalf("回切 v1 失败（历史版本应允许重新启用）: %v", err)
	}
	if v1Reenabled.Status != domain.RuleEnabled {
		t.Fatalf("回切后 v1 应为 enabled, 实际 %s", v1Reenabled.Status)
	}

	// 全库仅一个启用版本：应为 v1，v2 已被停用
	enabled, err = s.Rules.Enabled(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if enabled.ID != v1.ID {
		t.Fatalf("回切后启用版本应为 v1, 实际 id=%d", enabled.ID)
	}
	v2After, _ := s.Repos.Rules.Get(ctx, v2.ID)
	if v2After.Status != domain.RuleDisabled {
		t.Fatalf("回切后 v2 应被停用, 实际 %s", v2After.Status)
	}

	// 全库启用版本数恰好为 1
	assertSingleEnabled(t, s)

	// 再切回 v2：历史版本可被反复回切，且始终全库唯一启用
	if _, err := s.Rules.Enable(ctx, v2.ID, "值班"); err != nil {
		t.Fatalf("再次启用 v2 失败: %v", err)
	}
	enabled, err = s.Rules.Enabled(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if enabled.ID != v2.ID {
		t.Fatalf("再次切换后启用版本应为 v2, 实际 id=%d", enabled.ID)
	}
	assertSingleEnabled(t, s)
}

// assertSingleEnabled 断言全库恰好只有一个启用版本。
func assertSingleEnabled(t *testing.T, s *stack) {
	t.Helper()
	var n int
	if err := s.Store.DB().QueryRow(`SELECT COUNT(1) FROM rule_versions WHERE status=?`,
		domain.RuleEnabled).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("全库应仅 1 个启用版本, 实际 %d", n)
	}
}
