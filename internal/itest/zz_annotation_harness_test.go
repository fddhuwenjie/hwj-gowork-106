package itest

import (
	"testing"

	"icesvc/internal/domain"
)

func TestObservationLevelIsFrozenAtWrite(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	written, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID,
		SectionID: f.Section1,
		ObservedAt: testBase,
		ThicknessMM: 25,
		WindMS: 2,
		HumidityPct: 80,
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if written.Level != domain.LevelAlarm {
		t.Fatalf("第一版规则下应记录 alarm，实际 %s", written.Level)
	}

	next, err := s.Rules.Create(chainCtx, &domain.RuleVersion{
		VersionNo: "v2",
		WarnThicknessMM: 30,
		AlarmThicknessMM: 40,
		GrowthRateMMPerH: 4,
		MaxWindMS: 100,
		SafeThicknessMM: 5,
		CreatedBy: "tester",
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rules.Enable(chainCtx, next.ID, "tester"); err != nil {
		t.Fatal(err)
	}

	listed, err := s.Observations.ListBySection(chainCtx, f.Section1, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 {
		t.Fatalf("应查询到一条历史观测，实际 %d", len(listed))
	}
	if listed[0].Level != domain.LevelAlarm {
		t.Fatalf("历史观测应保留写入时等级 alarm，实际 %s", listed[0].Level)
	}
}
