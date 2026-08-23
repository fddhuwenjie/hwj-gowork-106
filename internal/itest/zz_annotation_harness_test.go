package itest

import (
    "fmt"
    "net/http"
    "testing"
    "time"
)

func TestIdempotencyKeyIsolatedAcrossScopes(t *testing.T) {
    s := newStack(t); f := s.setupFixture(t); ts := s.newHTTP(t)
    key := map[string]string{"Idempotency-Key":"shared-scope-key"}
    body := map[string]any{"ticket_no":"T-IDEM-SOURCE", "line_id":f.LineID, "circuit_id":f.CircuitID, "device_id":f.DeviceID, "applicant":"甲", "window_start":testBase.Add(time.Hour).Format(time.RFC3339), "window_end":testBase.Add(2*time.Hour).Format(time.RFC3339)}
    if code, _, _ := httpDo(t,"POST",ts.URL+"/api/v1/tickets",body,key); code != http.StatusCreated { t.Fatalf("建票失败: %d", code) }
    tk := makeTicket(t,s,f,"T-IDEM-SEAL",testBase.Add(3*time.Hour),testBase.Add(5*time.Hour))
    approved, err := s.Tickets.Approve(chainCtx,tk.ID,tk.Version,"长"); if err != nil { t.Fatal(err) }
    addConfirmedMeasures(t,s,f,approved.ID,testBase.Add(3*time.Hour),testBase.Add(5*time.Hour))
    isolated, err := s.Batches.Activate(chainCtx,approved.ID,approved.Version,"长"); if err != nil { t.Fatal(err) }
    code, resp, hdr := httpDo(t,"POST",fmt.Sprintf("%s/api/v1/tickets/%d/seal",ts.URL,isolated.ID),map[string]any{"version":isolated.Version,"actor":"长"},key)
    if code != http.StatusCreated { t.Fatalf("封存失败: %d %v",code,resp) }
    if hdr.Get("X-Idempotent-Replay") == "true" || resp["batch_no"] == nil { t.Fatalf("跨作用域不得重放建票响应: %v",resp) }
}
