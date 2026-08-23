package itest

import("testing"; "time"; "icesvc/internal/domain")
func TestLineDisableBlockedBySubmittedTicket(t *testing.T){s:=newStack(t);f:=s.setupFixture(t);tk:=makeTicket(t,s,f,"T-SUB-LINE",testBase.Add(time.Hour),testBase.Add(2*time.Hour));line,_:=s.Lines.Get(chainCtx,f.LineID);if _,err:=s.Lines.SetStatus(chainCtx,line.ID,line.Version,domain.StatusDisabled,"tester");err==nil{t.Fatal("提交票存在时线路停用必须失败")};got,_:=s.Lines.Get(chainCtx,line.ID);if got.Status!=domain.StatusActive||tk.Status!=domain.TicketSubmitted{t.Fatalf("状态错误: %+v %+v",got,tk)}}
