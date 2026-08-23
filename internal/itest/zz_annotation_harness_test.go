package itest

import (
    "testing"
    "time"

    "icesvc/internal/domain"
)

func TestIcingTrendUsesNewestObservationWindow(t *testing.T) {
    s := newStack(t)
    f := s.setupFixture(t)
    values := []float64{1, 2, 3, 2, 1}
    for i, value := range values {
        if _, err := s.Observations.Record(chainCtx, &domain.Observation{StationID: f.StationID, SectionID: f.Section1, ObservedAt: testBase.Add(time.Duration(i)*time.Hour), ThicknessMM: value, TemperatureC: -2, WindMS: 3, HumidityPct: 80}, "tester"); err != nil { t.Fatal(err) }
    }
    result, err := s.Queries.IcingTrend(chainCtx, f.Section1, 4)
    if err != nil { t.Fatal(err) }
    if result.Growing { t.Fatalf("最近观测持续下降，不应判为增长: %+v", result) }
    if len(result.Observations) != 4 || !result.Observations[0].ObservedAt.Equal(testBase.Add(time.Hour)) { t.Fatalf("应返回最新四条且按时间升序: %+v", result.Observations) }
}
