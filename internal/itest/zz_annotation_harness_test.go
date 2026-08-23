package itest

import (
    "testing"

    "icesvc/internal/domain"
)

func TestDuplicateCircuitSectionsLeaveNoPartialCircuit(t *testing.T) {
    s := newStack(t)
    f := s.setupFixture(t)
    var before int
    if err := s.Store.DB().QueryRow("SELECT COUNT(1) FROM circuits WHERE line_id=?", f.LineID).Scan(&before); err != nil { t.Fatal(err) }
    _, err := s.Topology.CreateCircuit(chainCtx, f.LineID, &domain.Circuit{Code: "C-DUP", Name: "重复区段回路", SectionIDs: []int64{f.Section1, f.Section1, f.Section2}}, "tester")
    if err == nil { t.Fatalf("重复区段的回路必须创建失败") }
    var after, partial int
    if err := s.Store.DB().QueryRow("SELECT COUNT(1) FROM circuits WHERE line_id=?", f.LineID).Scan(&after); err != nil { t.Fatal(err) }
    if err := s.Store.DB().QueryRow("SELECT COUNT(1) FROM circuits c LEFT JOIN circuit_sections cs ON cs.circuit_id=c.id WHERE c.code=?", "C-DUP").Scan(&partial); err != nil { t.Fatal(err) }
    if after != before || partial != 0 { t.Fatalf("失败创建不得留下主记录，之前 %d 条，之后 %d 条，残留 %d", before, after, partial) }
}
