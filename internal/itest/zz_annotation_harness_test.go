package itest

import (
    "testing"
    "time"
    "icesvc/internal/domain"
)

func TestLateObservationDoesNotPolluteRecentTrend(t *testing.T) {
    s := newStack(t); f := s.setupFixture(t)
    samples := []struct{at time.Time; mm float64}{{testBase,9},{testBase.Add(time.Hour),1},{testBase.Add(2*time.Hour),2},{testBase.Add(3*time.Hour),3},{testBase.Add(-time.Hour),0}}
    for _, x := range samples { if _, err := s.Observations.Record(chainCtx,&domain.Observation{StationID:f.StationID,SectionID:f.Section1,ObservedAt:x.at,ThicknessMM:x.mm,WindMS:2,HumidityPct:80},"tester"); err != nil { t.Fatal(err) } }
    got, err := s.Queries.IcingTrend(chainCtx,f.Section1,4); if err != nil { t.Fatal(err) }
    if !got.Growing { t.Fatalf("最近三条 1,2,3 应为增长: %+v",got.Observations) }
    if len(got.Observations)!=4 || !got.Observations[0].ObservedAt.Equal(testBase) || !got.Observations[3].ObservedAt.Equal(testBase.Add(3*time.Hour)) { t.Fatalf("最近窗口顺序错误: %+v",got.Observations) }
}
