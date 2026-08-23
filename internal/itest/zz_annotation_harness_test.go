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

func TestRestorationReviewRollsBackOnPermitConflict(t *testing.T) {
    s:=newStack(t); f:=s.setupFixture(t); batch,_:=prepareSealedBatchForHarness(t,s,f,"T-ROLLBACK")
    rs,err:=s.Restorations.Apply(chainCtx,batch.ID,"申请人","idem-review","tester"); if err!=nil {t.Fatal(err)}
    seeded:=&domain.Permit{PermitNo:"PERMIT-"+batch.BatchNo,BatchID:batch.ID,TicketID:batch.TicketID,IssuedBy:"预置",IssuedAt:testBase,ExpiresAt:testBase.Add(time.Hour),Status:domain.PermitIssued,CreatedAt:testBase,UpdatedAt:testBase}
    if err=s.Repos.Permits.Create(chainCtx,seeded); err!=nil {t.Fatal(err)}
    if _,err=s.Restorations.Review(chainCtx,rs.ID,rs.Version,"复核人",true,"","tester"); err==nil {t.Fatal("重复许可必须使复核失败")}
    current,err:=s.Repos.Restorations.Get(chainCtx,rs.ID); if err!=nil {t.Fatal(err)}
    if current.Status!=domain.RestorationApplied {t.Fatalf("失败后复电申请必须回滚为 applied: %+v",current)}
    currentBatch,err:=s.Batches.Get(chainCtx,batch.ID); if err!=nil {t.Fatal(err)}
    if currentBatch.Status!=domain.BatchSealed {t.Fatalf("失败后批次必须保持 sealed: %+v",currentBatch)}
}
