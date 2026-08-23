package itest

import (
    "testing"
    "time"
    "icesvc/internal/domain"
)

func prepareSealedBatchForHarness(t *testing.T, s *stack, f fixture, no string) (*domain.Batch, *domain.Ticket) {
    ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
    tk := makeTicket(t,s,f,no,ws,we); approved, err := s.Tickets.Approve(chainCtx,tk.ID,tk.Version,"长"); if err != nil { t.Fatal(err) }
    addConfirmedMeasures(t,s,f,approved.ID,ws,we)
    isolated, err := s.Batches.Activate(chainCtx,approved.ID,approved.Version,"长"); if err != nil { t.Fatal(err) }
    batch, err := s.Batches.Seal(chainCtx,isolated.ID,isolated.Version,"长",""); if err != nil { t.Fatal(err) }
    for i,sid := range []int64{f.Section1,f.Section2} { _, err=s.Batches.AddReading(chainCtx,batch.ID,&domain.Reading{SectionID:sid,MeasuredAt:testBase.Add(2*time.Hour+time.Duration(i)*time.Minute),ThicknessMM:1,MeasuredBy:"乙"},"tester"); if err != nil { t.Fatal(err) } }
    batch, err=s.Batches.Finish(chainCtx,batch.ID,batch.Version,"长"); if err != nil { t.Fatal(err) }
    return batch, isolated
}

func TestSealedBatchUsesFrozenRuleForRestoration(t *testing.T) {
    s:=newStack(t); f:=s.setupFixture(t); batch,_:=prepareSealedBatchForHarness(t,s,f,"T-RULE-FROZEN")
    strict,err:=s.Rules.Create(chainCtx,&domain.RuleVersion{VersionNo:"v-strict",WarnThicknessMM:8,AlarmThicknessMM:16,GrowthRateMMPerH:2,MaxWindMS:14,SafeThicknessMM:0.5,CreatedBy:"tester"},"tester"); if err!=nil {t.Fatal(err)}
    if _,err=s.Rules.Enable(chainCtx,strict.ID,"tester"); err!=nil {t.Fatal(err)}
    rs,err:=s.Restorations.Apply(chainCtx,batch.ID,"申请人","","tester"); if err!=nil {t.Fatal(err)}
    gaps,err:=s.Queries.RestorationGaps(chainCtx); if err!=nil {t.Fatal(err)}
    for _,g:=range gaps { for _,v:=range g.Gaps { if v=="unqualified-readings" {t.Fatalf("历史批次不得使用新阈值: %+v",g)} } }
    if _,err=s.Restorations.Review(chainCtx,rs.ID,rs.Version,"复核人",true,"","tester"); err!=nil {t.Fatalf("旧规则下达标的批次应可复电: %v",err)}
}
