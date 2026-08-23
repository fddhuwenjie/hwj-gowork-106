package itest

import (
    "testing"
    "time"

    "icesvc/internal/domain"
)

func TestBatchKeepsFrozenRuleAfterRuleSwitch(t *testing.T) {
    s := newStack(t)
    f := s.setupFixture(t)
    batch, _ := chainToExecutingBatch(t, s, f)
    for i, sid := range []int64{f.Section1, f.Section2} {
        if _, err := s.Batches.AddReading(chainCtx, batch.ID, &domain.Reading{SectionID: sid, MeasuredAt: testBase.Add(2*time.Hour + time.Duration(i)*time.Minute), ThicknessMM: 4, MeasuredBy: "巡检员"}, "tester"); err != nil { t.Fatal(err) }
    }
    stricter, err := s.Rules.Create(chainCtx, &domain.RuleVersion{VersionNo: "v2-strict", WarnThicknessMM: 8, AlarmThicknessMM: 15, GrowthRateMMPerH: 1, MaxWindMS: 12, SafeThicknessMM: 3, CreatedBy: "tester"}, "tester")
    if err != nil { t.Fatal(err) }
    if _, err := s.Rules.Enable(chainCtx, stricter.ID, "tester"); err != nil { t.Fatal(err) }
    unfinished, err := s.Queries.UnfinishedSections(chainCtx)
    if err != nil { t.Fatal(err) }
    for _, item := range unfinished { if item.BatchID == batch.ID { t.Fatalf("旧批次不应按新规则标为未完成: %+v", item) } }
    sealed, err := s.Batches.Finish(chainCtx, batch.ID, batch.Version, "调度长")
    if err != nil { t.Fatalf("旧批次应按冻结规则完成: %v", err) }
    if sealed.Status != domain.BatchSealed { t.Fatalf("批次应为 sealed，实际 %s", sealed.Status) }
}
