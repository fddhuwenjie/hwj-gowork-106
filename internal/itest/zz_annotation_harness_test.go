package itest

import (
    "testing"

    "icesvc/internal/domain"
)

func TestFailedRuleEnableLeavesAllVersionsUnchanged(t *testing.T) {
    s := newStack(t)
    f := s.setupFixture(t)
    draft, err := s.Rules.Create(chainCtx, &domain.RuleVersion{VersionNo: "draft-safe", WarnThicknessMM: 11, AlarmThicknessMM: 21, GrowthRateMMPerH: 2, MaxWindMS: 14, SafeThicknessMM: 5, CreatedBy: "tester"}, "tester")
    if err != nil { t.Fatal(err) }
    if _, err := s.Rules.Enable(chainCtx, 999999, "tester"); err == nil { t.Fatalf("不存在规则的启用请求必须失败") }
    enabled, err := s.Rules.Enabled(chainCtx)
    if err != nil { t.Fatal(err) }
    if enabled == nil || enabled.ID != f.RuleID { t.Fatalf("失败后原启用规则必须保持，实际 %+v", enabled) }
    all, err := s.Rules.List(chainCtx, 0, 20)
    if err != nil { t.Fatal(err) }
    for _, rv := range all { if rv.ID == draft.ID && rv.Status != domain.RuleDraft { t.Fatalf("无关草稿状态被改变: %+v", rv) } }
}
