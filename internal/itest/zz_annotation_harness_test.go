package itest

import (
    "testing"

    "icesvc/internal/domain"
)

func TestObservationMustMatchStationBoundSection(t *testing.T) {
    s := newStack(t)
    f := s.setupFixture(t)
    _, err := s.Observations.Record(chainCtx, &domain.Observation{StationID: f.StationID, SectionID: f.Section2, ObservedAt: testBase, ThicknessMM: 12, TemperatureC: -3, WindMS: 4, HumidityPct: 85}, "tester")
    if err == nil { t.Fatalf("气象站不得给未绑定区段上报观测") }
    items, listErr := s.Observations.ListBySection(chainCtx, f.Section2, 0, 10)
    if listErr != nil { t.Fatal(listErr) }
    if len(items) != 0 { t.Fatalf("错误区段不应留下观测，实际 %+v", items) }
}
