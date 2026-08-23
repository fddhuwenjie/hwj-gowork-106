package itest

import (
    "fmt"
    "testing"
    "time"
    "icesvc/internal/domain"
)

func TestDeviceConflictQueryExcludesDraftsAndDisjointWindows(t *testing.T) {
    s := newStack(t); f := s.setupFixture(t)
    for i, win := range [][2]time.Time{{testBase.Add(time.Hour),testBase.Add(2*time.Hour)},{testBase.Add(3*time.Hour),testBase.Add(4*time.Hour)},{testBase.Add(90*time.Minute),testBase.Add(150*time.Minute)}} {
        _, err := s.Tickets.Create(chainCtx,&domain.Ticket{TicketNo:fmt.Sprintf("T-DRAFT-%d",i),LineID:f.LineID,CircuitID:f.CircuitID,DeviceID:f.DeviceID,Applicant:"甲",WindowStart:win[0],WindowEnd:win[1]},"tester"); if err != nil { t.Fatal(err) }
    }
    got, err := s.Queries.DeviceConflicts(chainCtx,testBase,testBase.Add(6*time.Hour)); if err != nil { t.Fatal(err) }
    if len(got)!=0 { t.Fatalf("草稿票不得形成设备冲突: %+v",got) }
}
