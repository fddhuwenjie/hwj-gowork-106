package itest

import (
	"testing"

	"icesvc/internal/domain"
)

// TestEnableNonexistentRuleDoesNotMutate 复现：启用不存在的规则编号时，请求虽失败，
// 但原启用规则被置 disabled、待审核草稿也被一并停用。
// 本测试先复现该失败，确认修复后原启用版本与草稿均保持不变。
func TestEnableNonexistentRuleDoesNotMutate(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t) // 创建并启用一条规则 v1（f.RuleID）
	ctx := chainCtx

	// 另建一条待审核草稿 v2
	draft, err := s.Rules.Create(ctx, &domain.RuleVersion{
		VersionNo: "v2", WarnThicknessMM: 12, AlarmThicknessMM: 22,
		GrowthRateMMPerH: 2, MaxWindMS: 15, SafeThicknessMM: 5, CreatedBy: "tester",
	}, "tester")
	if err != nil {
		t.Fatalf("建档草稿失败: %v", err)
	}

	// 快照启用版本与草稿的初始状态
	enabledBefore, err := s.Repos.Rules.Enabled(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if enabledBefore == nil || enabledBefore.ID != f.RuleID {
		t.Fatalf("初始应存在启用规则 v1, 实际 %+v", enabledBefore)
	}
	draftBefore, err := s.Repos.Rules.Get(ctx, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	if draftBefore.Status != domain.RuleDraft {
		t.Fatalf("草稿初始应为 draft, 实际 %s", draftBefore.Status)
	}

	// 误操作：请求启用不存在的规则编号（999999 不存在）
	if _, err := s.Rules.Enable(ctx, 999999, "tester"); err == nil {
		t.Fatalf("启用不存在的规则编号必须返回错误")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeNotFound {
		t.Fatalf("期望 NOT_FOUND, 实际 %v", err)
	}

	// 失败请求不应改变任何规则状态：启用版本仍 enabled，草稿仍 draft
	enabledAfter, err := s.Repos.Rules.Enabled(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if enabledAfter == nil || enabledAfter.ID != f.RuleID || enabledAfter.Status != domain.RuleEnabled {
		t.Fatalf("失败请求后原启用规则必须保持 enabled, 实际 %+v", enabledAfter)
	}
	draftAfter, err := s.Repos.Rules.Get(ctx, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	if draftAfter.Status != domain.RuleDraft {
		t.Fatalf("失败请求后草稿必须保持 draft, 实际 %s", draftAfter.Status)
	}
}
