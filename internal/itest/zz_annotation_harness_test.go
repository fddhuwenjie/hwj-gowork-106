package itest

import (
    "testing"
    "icesvc/internal/domain"
)

func TestRuleReactivationRollbackIsAtomic(t *testing.T) {
    s := newStack(t); s.setupFixture(t); first, err := s.Rules.Enabled(chainCtx); if err != nil || first == nil { t.Fatal("缺少初始规则") }
    second, err := s.Rules.Create(chainCtx,&domain.RuleVersion{VersionNo:"v2",WarnThicknessMM:9,AlarmThicknessMM:18,GrowthRateMMPerH:2,MaxWindMS:14,SafeThicknessMM:4,CreatedBy:"tester"},"tester"); if err != nil { t.Fatal(err) }
    if _, err = s.Rules.Enable(chainCtx,second.ID,"tester"); err != nil { t.Fatal(err) }
    if _, err = s.Rules.Enable(chainCtx,first.ID,"tester"); err != nil { t.Fatalf("历史规则应可重新启用: %v",err) }
    current, err := s.Rules.Enabled(chainCtx); if err != nil || current == nil || current.ID != first.ID { t.Fatalf("切换结果错误: %+v %v",current,err) }
}
