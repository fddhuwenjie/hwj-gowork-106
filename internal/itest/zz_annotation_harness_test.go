package itest

import("testing"; "time"; "icesvc/internal/domain")
func TestMeasureRejectsExternalSection(t *testing.T){s:=newStack(t);f:=s.setupFixture(t);tk:=makeTicket(t,s,f,"T-MEASURE-X",testBase.Add(time.Hour),testBase.Add(3*time.Hour));ap,err:=s.Tickets.Approve(chainCtx,tk.ID,tk.Version,"长");if err!=nil{t.Fatal(err)};x,err:=s.Topology.AddSection(chainCtx,f.LineID,&domain.Section{Code:"S-EXT",SeqNo:9,StartTower:"X",EndTower:"Y",LengthKM:1},"tester");if err!=nil{t.Fatal(err)};_,err=s.Measures.Add(chainCtx,ap.ID,&domain.Measure{SectionID:x.ID,Type:domain.MeasureIsolation,AppliedBy:"乙",EffectiveFrom:testBase,EffectiveUntil:testBase.Add(4*time.Hour)},"tester");if err==nil{t.Fatal("外部区段措施必须拒绝")}}
