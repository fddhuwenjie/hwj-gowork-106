package itest

import (
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestObservationLevelFrozenAcrossRuleSwitch 复现并验证：风险规则切换后，
// 历史观测的风险等级必须保持入库时刻的值，不随新规则重算；新旧观测互不影响。
//
// 观测为"不可变观测事实"（见 docs/domain.md、docs/data-model.md），等级应在写入时
// 按当时启用规则确定并长期保留。若查询路径用"当前启用规则"重算历史等级，调度员
// 切换规则后再查此前上报的观测，看到的等级会与当时入库结果不一致。
func TestObservationLevelFrozenAcrossRuleSwitch(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t) // v1：warn=10, alarm=20, max_wind=15, safe=5

	// v1 下上报 12mm 观测：12>=10(warn) 且 <20(alarm)、风速未超限 → warn
	old, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1,
		ObservedAt: testBase, ThicknessMM: 12, TemperatureC: -3, WindMS: 4, HumidityPct: 88,
	}, "tester")
	if err != nil {
		t.Fatalf("记录历史观测失败: %v", err)
	}
	if old.Level != domain.LevelWarn {
		t.Fatalf("v1 下 12mm 期望 warn, 实际 %s", old.Level)
	}

	// 切换到 v2：warn=15（同一 12mm 在 v2 下应为 none）
	v2, err := s.Rules.Create(chainCtx, &domain.RuleVersion{
		VersionNo: "v2", WarnThicknessMM: 15, AlarmThicknessMM: 25,
		GrowthRateMMPerH: 2, MaxWindMS: 15, SafeThicknessMM: 5, CreatedBy: "tester",
	}, "tester")
	if err != nil {
		t.Fatalf("建档 v2 失败: %v", err)
	}
	if _, err := s.Rules.Enable(chainCtx, v2.ID, "tester"); err != nil {
		t.Fatalf("启用 v2 失败: %v", err)
	}

	// v2 下上报同样 12mm 观测：12<15 → none（证明新规则对新观测生效）
	fresh, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1,
		ObservedAt: testBase.Add(time.Hour), ThicknessMM: 12, TemperatureC: -3, WindMS: 4, HumidityPct: 88,
	}, "tester")
	if err != nil {
		t.Fatalf("记录新观测失败: %v", err)
	}
	if fresh.Level != domain.LevelNone {
		t.Fatalf("v2 下 12mm 期望 none, 实际 %s", fresh.Level)
	}

	// 查询历史：旧观测等级必须仍是 warn（入库时刻值），不被 v2 重算为 none
	list, err := s.Observations.ListBySection(chainCtx, f.Section1, 0, 100)
	if err != nil {
		t.Fatalf("查询观测失败: %v", err)
	}
	var gotOld, gotFresh string
	for _, o := range list {
		if o.ID == old.ID {
			gotOld = o.Level
		}
		if o.ID == fresh.ID {
			gotFresh = o.Level
		}
	}
	if gotOld != domain.LevelWarn {
		t.Fatalf("历史观测等级被新规则篡改：期望 warn（入库值），实际 %q", gotOld)
	}
	if gotFresh != domain.LevelNone {
		t.Fatalf("新观测等级不正确：期望 none，实际 %q", gotFresh)
	}
}
