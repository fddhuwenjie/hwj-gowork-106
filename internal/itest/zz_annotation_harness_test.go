package itest

import (
    "testing"
    "time"
    "icesvc/internal/domain"
)

func TestTicketRejectsCircuitFromAnotherLine(t *testing.T) {
    s:=newStack(t); f:=s.setupFixture(t)
    other,err:=s.Lines.Create(chainCtx,&domain.Line{Code:"L-CROSS",Name:"跨线",VoltageLevel:"500kV",Region:"华北"},"tester"); if err!=nil {t.Fatal(err)}
    sec,err:=s.Topology.AddSection(chainCtx,other.ID,&domain.Section{Code:"X01",SeqNo:1,StartTower:"X1",EndTower:"X2",LengthKM:5},"tester"); if err!=nil {t.Fatal(err)}
    circuit,err:=s.Topology.CreateCircuit(chainCtx,other.ID,&domain.Circuit{Code:"XC",Name:"跨线路回路",SectionIDs:[]int64{sec.ID}},"tester"); if err!=nil {t.Fatal(err)}
    _,err=s.Tickets.Create(chainCtx,&domain.Ticket{TicketNo:"T-CROSS-CIRCUIT",LineID:f.LineID,CircuitID:circuit.ID,DeviceID:f.DeviceID,Applicant:"甲",WindowStart:testBase.Add(time.Hour),WindowEnd:testBase.Add(3*time.Hour)},"tester")
    if err==nil {t.Fatal("跨线路回路的作业票必须被拒绝")}
}
