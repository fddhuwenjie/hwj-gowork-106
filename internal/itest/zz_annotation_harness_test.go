package itest

import (
	"strconv"
	"testing"
	"time"

	"icesvc/internal/domain"
)

func TestWarningScanKeepsCursorAtomic(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	var observations []*domain.Observation
	for i := 0; i < 2; i++ {
		o, err := s.Observations.Record(chainCtx, &domain.Observation{
			StationID: f.StationID,
			SectionID: f.Section1,
			ObservedAt: testBase.Add(time.Duration(i) * time.Hour),
			ThicknessMM: 25,
			WindMS: 2,
			HumidityPct: 80,
		}, "tester")
		if err != nil {
			t.Fatal(err)
		}
		observations = append(observations, o)
	}

	duplicate := &domain.Warning{
		RuleVersionID: 1,
		SectionID: f.Section1,
		ObservationID: observations[1].ID,
		Level: domain.LevelAlarm,
		Message: "已存在的预警",
		Status: domain.WarningOpen,
		CreatedAt: testBase,
	}
	if err := s.Repos.Warnings.Create(chainCtx, duplicate); err != nil {
		t.Fatal(err)
	}

	created, err := s.Warnings.ScanOnce(chainCtx)
	if err != nil {
		t.Fatalf("扫描应幂等跳过已存在预警并原子推进游标: %v", err)
	}
	if created != 1 {
		t.Fatalf("应只新增一条预警，实际 %d", created)
	}
	warnings, err := s.Warnings.List(chainCtx, domain.WarningOpen, f.Section1, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 2 {
		t.Fatalf("应保留一条既有预警并新增一条，实际 %d", len(warnings))
	}
	cursor, err := s.Repos.Jobs.GetState(chainCtx, domain.JobStateWarningScan)
	if err != nil {
		t.Fatal(err)
	}
	if cursor != strconv.FormatInt(observations[1].ID, 10) {
		t.Fatalf("游标应推进到 %d，实际 %s", observations[1].ID, cursor)
	}
}
