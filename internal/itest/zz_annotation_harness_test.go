package itest

import (
	"context"
	"testing"

	"icesvc/internal/domain"
)

// TestRestorationReviewUsesWholeLineWarningScope verifies that restoration
// approval considers every open warning on the owning line, including sections
// outside the sealed circuit snapshot.
func TestRestorationReviewUsesWholeLineWarningScope(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()

	// Shift line IDs away from batch IDs so an accidental batch/line ID mix-up
	// cannot pass by coincidence.
	if _, err := s.Lines.Create(ctx, &domain.Line{
		Code: "L-DUMMY", Name: "占位线路", VoltageLevel: "220kV", Region: "华北",
	}, "tester"); err != nil {
		t.Fatal(err)
	}
	f := s.setupFixture(t)
	extra, err := s.Topology.AddSection(ctx, f.LineID, &domain.Section{
		Code: "S-OUT", SeqNo: 99, StartTower: "T900", EndTower: "T920", LengthKM: 3,
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	station, err := s.Stations.Create(ctx, &domain.Station{
		Code: "WS-OUT", Name: "回路外气象站", LineID: f.LineID, SectionID: extra.ID,
	}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Observations.Record(ctx, &domain.Observation{
		StationID: station.ID, SectionID: extra.ID, ObservedAt: testBase,
		ThicknessMM: 25, TemperatureC: -5, WindMS: 6, HumidityPct: 90,
	}, "tester"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Warnings.ScanOnce(ctx); err != nil || n != 1 {
		t.Fatalf("应生成线路上的回路外预警, n=%d err=%v", n, err)
	}

	batch := chainToSealedBatch(t, s, f)
	rs, err := s.Restorations.Apply(ctx, batch.ID, "申请人", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restorations.Review(ctx, rs.ID, rs.Version, "复核人", true, "", "tester"); err == nil {
		t.Fatalf("同线路任一区段仍有未闭环预警时不得签发复电许可")
	}
	permit, err := s.Repos.Permits.GetByBatch(ctx, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if permit != nil {
		t.Fatalf("复核拒绝后不得留下许可: %+v", permit)
	}
	warnings, err := s.Warnings.List(ctx, domain.WarningOpen, extra.ID, 0, 10)
	if err != nil || len(warnings) != 1 {
		t.Fatalf("回路外风险应保持 open, warnings=%+v err=%v", warnings, err)
	}
}
