package itest

import (
	"testing"

	"icesvc/internal/domain"
)

func TestRuleVersionCanBeReenabled(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	v2, err := s.Rules.Create(chainCtx, &domain.RuleVersion{
		VersionNo: "v2",
		WarnThicknessMM: 12,
		AlarmThicknessMM: 24,
		GrowthRateMMPerH: 3,
		MaxWindMS: 18,
		SafeThicknessMM: 5,
		CreatedBy: "tester",
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rules.Enable(chainCtx, v2.ID, "tester"); err != nil {
		t.Fatal(err)
	}

	rolledBack, err := s.Rules.Enable(chainCtx, f.RuleID, "tester")
	if err != nil {
		t.Fatalf("应允许重新启用已停用的历史规则版本: %v", err)
	}
	if rolledBack.ID != f.RuleID || rolledBack.Status != domain.RuleEnabled {
		t.Fatalf("回切后应启用 v1，实际 %+v", rolledBack)
	}

	rules, err := s.Rules.List(chainCtx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	enabled := 0
	for _, rule := range rules {
		if rule.Status == domain.RuleEnabled {
			enabled++
			if rule.ID != f.RuleID {
				t.Fatalf("回切后启用的规则应为 v1，实际 %s", rule.VersionNo)
			}
		}
	}
	if enabled != 1 {
		t.Fatalf("全库应恰好有一个启用规则，实际 %d", enabled)
	}
}
