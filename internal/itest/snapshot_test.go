package itest

import (
	"encoding/json"
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestTopologyFrozen 拓扑快照冻结：封存后线路拓扑不可变更；批次关闭后解冻。
func TestTopologyFrozen(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	batch, tk := chainToExecutingBatch(t, s, f)

	// 封存期间：新增区段必须被拒绝（FROZEN）
	_, err := s.Topology.AddSection(chainCtx, f.LineID, &domain.Section{
		Code: "S09", SeqNo: 9, StartTower: "T100", EndTower: "T110", LengthKM: 5,
	}, "tester")
	if err == nil {
		t.Fatalf("拓扑冻结期间新增区段必须失败")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeFrozen {
		t.Fatalf("期望 FROZEN, 实际 %v", err)
	}

	// 封存期间：停用区段必须被拒绝
	sec, _ := s.Repos.Sections.Get(chainCtx, f.Section1)
	if _, err := s.Topology.SetSectionStatus(chainCtx, f.Section1, sec.Version, domain.StatusDisabled, "tester"); err == nil {
		t.Fatalf("拓扑冻结期间停用区段必须失败")
	}

	// 快照校验：批次快照包含原始拓扑
	var topo domain.TopologySnapshotData
	if err := json.Unmarshal([]byte(batch.TopologySnapshot), &topo); err != nil {
		t.Fatalf("快照解析失败: %v", err)
	}
	if len(topo.Sections) != 2 || topo.Line.Code != "L500-A" || topo.Circuit.Code != "C1" {
		t.Fatalf("拓扑快照内容不正确: %+v", topo)
	}
	var icing map[int64]domain.IcingPoint
	if err := json.Unmarshal([]byte(batch.IcingSnapshot), &icing); err != nil {
		t.Fatalf("覆冰快照解析失败: %v", err)
	}

	// 完成批次（走完全部流程关闭票）后：拓扑解冻
	s.Clk.Advance(3 * time.Hour)
	for i, secID := range []int64{f.Section1, f.Section2} {
		if _, err := s.Batches.AddReading(chainCtx, batch.ID, &domain.Reading{
			SectionID: secID, MeasuredAt: testBase.Add(2*time.Hour + time.Duration(i)*30*time.Minute),
			ThicknessMM: 1.5, MeasuredBy: "丁",
		}, "tester"); err != nil {
			t.Fatal(err)
		}
	}
	batch, err = s.Batches.Finish(chainCtx, batch.ID, batch.Version, "调度长")
	if err != nil {
		t.Fatal(err)
	}
	rs, err := s.Restorations.Apply(chainCtx, batch.ID, "戊", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restorations.Review(chainCtx, rs.ID, rs.Version, "己", true, "", "tester"); err != nil {
		t.Fatal(err)
	}
	tk, _ = s.Tickets.Get(chainCtx, tk.ID)
	if tk.Status != domain.TicketClosed {
		t.Fatalf("票应已关闭")
	}
	if _, err := s.Topology.AddSection(chainCtx, f.LineID, &domain.Section{
		Code: "S09", SeqNo: 9, StartTower: "T100", EndTower: "T110", LengthKM: 5,
	}, "tester"); err != nil {
		t.Fatalf("批次关闭后拓扑应解冻: %v", err)
	}
}

// TestIcingSnapshotContent 覆冰等级快照内容冻结。
func TestIcingSnapshotContent(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	// 封存前一条观测
	if _, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1, ObservedAt: testBase,
		ThicknessMM: 12, TemperatureC: -3, WindMS: 5, HumidityPct: 88,
	}, "tester"); err != nil {
		t.Fatal(err)
	}
	batch, _ := chainToExecutingBatch(t, s, f)

	var icing map[int64]domain.IcingPoint
	if err := json.Unmarshal([]byte(batch.IcingSnapshot), &icing); err != nil {
		t.Fatal(err)
	}
	pt, ok := icing[f.Section1]
	if !ok || pt.ThicknessMM != 12 || pt.Level != domain.LevelWarn {
		t.Fatalf("覆冰快照不正确: %+v", icing)
	}

	// 封存后新观测不改变既有快照
	if _, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1, ObservedAt: testBase.Add(2 * time.Hour),
		ThicknessMM: 22, TemperatureC: -4, WindMS: 6, HumidityPct: 90,
	}, "tester"); err != nil {
		t.Fatal(err)
	}
	batch2, _ := s.Batches.Get(chainCtx, batch.ID)
	var icing2 map[int64]domain.IcingPoint
	if err := json.Unmarshal([]byte(batch2.IcingSnapshot), &icing2); err != nil {
		t.Fatal(err)
	}
	if icing2[f.Section1].ThicknessMM != 12 {
		t.Fatalf("快照必须保持封存时刻值")
	}
}
