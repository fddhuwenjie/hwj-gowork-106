package itest

import (
    "testing"

    "icesvc/internal/domain"
)

func TestDisabledRuleCanBeEnabledAgain(t *testing.T) {
    s := newStack(t)
    f := s.setupFixture(t)
    v2, err := s.Rules.Create(chainCtx, &domain.RuleVersion{VersionNo: "v2-switch", WarnThicknessMM: 12, AlarmThicknessMM: 22, GrowthRateMMPerH: 3, MaxWindMS: 16, SafeThicknessMM: 6, CreatedBy: "tester"}, "tester")
    if err != nil { t.Fatal(err) }
    if _, err := s.Rules.Enable(chainCtx, v2.ID, "tester"); err != nil { t.Fatal(err) }
    restored, err := s.Rules.Enable(chainCtx, f.RuleID, "tester")
    if err != nil { t.Fatalf("停用的历史规则应可重新启用: %v", err) }
    if restored.Status != domain.RuleEnabled { t.Fatalf("v1 应重新 enabled: %+v", restored) }
    current, err := s.Rules.Enabled(chainCtx)
    if err != nil || current == nil || current.ID != f.RuleID { t.Fatalf("当前启用规则错误: %+v %v", current, err) }
    versions, _ := s.Rules.List(chainCtx, 0, 10)
    for _, rv := range versions { if rv.ID == v2.ID && rv.Status != domain.RuleDisabled { t.Fatalf("v2 应被停用: %+v", rv) } }
}
