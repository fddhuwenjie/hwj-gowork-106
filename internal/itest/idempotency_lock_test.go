package itest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"icesvc/internal/domain"
)

// httpDo 发起 HTTP 请求并解码 JSON 响应。
func httpDo(t *testing.T, method, url string, body any, headers map[string]string) (int, map[string]any, http.Header) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return resp.StatusCode, out, resp.Header
}

// TestIdempotentTicketCreate 幂等创建：相同幂等键重放返回首个响应。
func TestIdempotentTicketCreate(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ts := s.newHTTP(t)

	body := map[string]any{
		"ticket_no": "T-IDEM-1", "line_id": f.LineID, "circuit_id": f.CircuitID,
		"device_id": f.DeviceID, "applicant": "甲",
		"window_start": testBase.Add(time.Hour).Format(time.RFC3339),
		"window_end":   testBase.Add(3 * time.Hour).Format(time.RFC3339),
	}
	headers := map[string]string{"Idempotency-Key": "key-abc"}

	code1, resp1, _ := httpDo(t, "POST", ts.URL+"/api/v1/tickets", body, headers)
	if code1 != http.StatusCreated {
		t.Fatalf("首次创建失败: %d %v", code1, resp1)
	}
	code2, resp2, hdr2 := httpDo(t, "POST", ts.URL+"/api/v1/tickets", body, headers)
	if code2 != http.StatusCreated {
		t.Fatalf("重放应返回首次状态码, 实际 %d", code2)
	}
	if hdr2.Get("X-Idempotent-Replay") != "true" {
		t.Fatalf("缺少 X-Idempotent-Replay 头")
	}
	if resp1["id"] != resp2["id"] {
		t.Fatalf("重放响应必须与首次一致")
	}

	// 相同幂等键不同请求体 → 409
	body["applicant"] = "别人"
	code3, _, _ := httpDo(t, "POST", ts.URL+"/api/v1/tickets", body, headers)
	if code3 != http.StatusConflict {
		t.Fatalf("同键不同体必须 409, 实际 %d", code3)
	}

	// 数据库中仅一张票
	_, page, _ := httpDo(t, "GET", ts.URL+"/api/v1/tickets?limit=100", nil, nil)
	items := page["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("幂等重放不得产生重复票, 实际 %d", len(items))
	}
}

// isolateTicket 把作业票经 HTTP 走到 isolated：提交→审批→措施确认→启用。
func isolateTicket(t *testing.T, tsURL string, f fixture, ticketNo string, ws, we time.Time) int64 {
	t.Helper()
	base := tsURL + "/api/v1"
	post := func(path string, body any) (int, map[string]any) {
		code, resp, _ := httpDo(t, "POST", base+path, body, nil)
		return code, resp
	}
	code, resp := post("/tickets", map[string]any{
		"ticket_no": ticketNo, "line_id": f.LineID, "circuit_id": f.CircuitID,
		"device_id": f.DeviceID, "applicant": "乙",
		"window_start": ws.Format(time.RFC3339), "window_end": we.Format(time.RFC3339),
	})
	if code != http.StatusCreated {
		t.Fatalf("创建票失败: %d %v", code, resp)
	}
	tid := int64(resp["id"].(float64))
	ver := int64(resp["version"].(float64))
	code, _ = post(fmt.Sprintf("/tickets/%d/submit", tid), map[string]any{"version": ver, "actor": "乙"})
	if code != http.StatusOK {
		t.Fatalf("提交失败: %d", code)
	}
	code, resp = post(fmt.Sprintf("/tickets/%d/approve", tid), map[string]any{"version": ver + 1, "actor": "长"})
	ver = int64(resp["version"].(float64))
	mFrom, mUntil := ws.Add(-30*time.Minute), we.Add(time.Hour)
	for _, secID := range []int64{f.Section1, f.Section2} {
		for _, mtype := range []string{"isolation", "grounding"} {
			code, resp = post(fmt.Sprintf("/tickets/%d/measures", tid), map[string]any{
				"section_id": secID, "type": mtype, "applied_by": "乙",
				"effective_from":  mFrom.Format(time.RFC3339),
				"effective_until": mUntil.Format(time.RFC3339),
			})
			if code != http.StatusCreated {
				t.Fatalf("布置措施失败: %d %v", code, resp)
			}
			mid := int64(resp["id"].(float64))
			mver := int64(resp["version"].(float64))
			code, _ = post(fmt.Sprintf("/measures/%d/confirm", mid), map[string]any{"version": mver, "confirmed_by": "丙"})
			if code != http.StatusOK {
				t.Fatalf("确认措施失败: %d", code)
			}
		}
	}
	code, _ = post(fmt.Sprintf("/tickets/%d/activate", tid), map[string]any{"version": ver, "actor": "长"})
	if code != http.StatusOK {
		t.Fatalf("启用失败: %d", code)
	}
	return tid
}

// TestIdempotentCrossScope 跨业务作用域共用幂等键：
// 同一幂等键先用于创建作业票（tickets 作用域），之后又用于封存另一张已完成隔离的
// 作业票（seal 作用域）。不同业务作用域应各自保存和校验幂等结果，因此封存必须照常
// 生成批次，而不是回放或拒绝于建票作用域的结果。
func TestIdempotentCrossScope(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ts := s.newHTTP(t)

	const key = "shared-cross-scope-key"
	headers := map[string]string{"Idempotency-Key": key}

	// 1) 幂等键先用于创建作业票 A（tickets 作用域）。
	wsA, weA := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	createBody := map[string]any{
		"ticket_no": "T-X-A", "line_id": f.LineID, "circuit_id": f.CircuitID,
		"device_id": f.DeviceID, "applicant": "甲",
		"window_start": wsA.Format(time.RFC3339), "window_end": weA.Format(time.RFC3339),
	}
	codeA, respA, _ := httpDo(t, "POST", ts.URL+"/api/v1/tickets", createBody, headers)
	if codeA != http.StatusCreated {
		t.Fatalf("建票 A 失败: %d %v", codeA, respA)
	}

	// 2) 另一张作业票 B 走到 isolated，随后用同一个幂等键在 seal 作用域封存。
	wsB, weB := testBase.Add(10*time.Hour), testBase.Add(13*time.Hour)
	tidB := isolateTicket(t, ts.URL, f, "T-X-B", wsB, weB)

	_, tB, _ := httpDo(t, "GET", ts.URL+"/api/v1/tickets/"+fmt.Sprint(tidB), nil, nil)
	verB := int64(tB["version"].(float64))
	if tB["status"] != domain.TicketIsolated {
		t.Fatalf("票 B 应为 isolated, 实际 %v", tB["status"])
	}

	sealBody := map[string]any{"version": verB, "actor": "长"}
	codeSeal, respSeal, hdrSeal := httpDo(t, "POST",
		ts.URL+"/api/v1/tickets/"+fmt.Sprint(tidB)+"/seal", sealBody, headers)

	// 封存是 seal 作用域的首个使用，必须成功生成批次。
	if codeSeal != http.StatusCreated {
		t.Fatalf("跨作用域封存应成功生成批次, 实际 %d %v (replay=%q)",
			codeSeal, respSeal, hdrSeal.Get("X-Idempotent-Replay"))
	}
	if hdrSeal.Get("X-Idempotent-Replay") == "true" {
		t.Fatalf("跨作用域封存不得回放 tickets 作用域的响应")
	}
	batchNo, _ := respSeal["batch_no"].(string)
	if batchNo == "" || respSeal["status"] != domain.BatchExecuting {
		t.Fatalf("封存响应应为新建批次, 实际 %v", respSeal)
	}

	// 批次确实落库一张。
	_, batches, _ := httpDo(t, "GET", ts.URL+"/api/v1/batches?limit=100", nil, nil)
	if items := batches["items"].([]any); len(items) != 1 {
		t.Fatalf("应仅生成 1 张批次, 实际 %d", len(items))
	}

	// 3) 同作用域重放仍然有效：再次用同一键封存同一票 → 回放首次封存响应。
	codeReplay, respReplay, hdrReplay := httpDo(t, "POST",
		ts.URL+"/api/v1/tickets/"+fmt.Sprint(tidB)+"/seal", sealBody, headers)
	if codeReplay != http.StatusCreated {
		t.Fatalf("同作用域重放应返回首次状态码, 实际 %d", codeReplay)
	}
	if hdrReplay.Get("X-Idempotent-Replay") != "true" {
		t.Fatalf("同作用域重放应标记 X-Idempotent-Replay: true")
	}
	if respSeal["id"] != respReplay["id"] {
		t.Fatalf("重放响应必须与首次封存一致")
	}

	// 重放不得新增批次。
	_, batches2, _ := httpDo(t, "GET", ts.URL+"/api/v1/batches?limit=100", nil, nil)
	if items := batches2["items"].([]any); len(items) != 1 {
		t.Fatalf("重放不得新增批次, 实际 %d", len(items))
	}

	// 4) 建票作用域的同键重放也仍有效（确认未因 seal 作用域写入而被污染）。
	codeA2, respA2, hdrA2 := httpDo(t, "POST", ts.URL+"/api/v1/tickets", createBody, headers)
	if codeA2 != http.StatusCreated {
		t.Fatalf("tickets 作用域重放应返回首次状态码, 实际 %d", codeA2)
	}
	if hdrA2.Get("X-Idempotent-Replay") != "true" {
		t.Fatalf("tickets 作用域重放应标记 X-Idempotent-Replay: true")
	}
	if respA["id"] != respA2["id"] {
		t.Fatalf("tickets 作用域重放响应必须与首次一致")
	}
}

// TestOptimisticLock 乐观锁：过期版本更新必须冲突。
func TestOptimisticLock(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ts := s.newHTTP(t)

	create := map[string]any{
		"ticket_no": "T-LOCK", "line_id": f.LineID, "circuit_id": f.CircuitID,
		"device_id": f.DeviceID, "applicant": "甲",
		"window_start": testBase.Add(time.Hour).Format(time.RFC3339),
		"window_end":   testBase.Add(3 * time.Hour).Format(time.RFC3339),
	}
	_, resp, _ := httpDo(t, "POST", ts.URL+"/api/v1/tickets", create, nil)
	id := int64(resp["id"].(float64))
	version := int64(resp["version"].(float64))

	// 第一次提交成功
	code, _, _ := httpDo(t, "POST", fmt.Sprintf("%s/api/v1/tickets/%d/submit", ts.URL, id),
		map[string]any{"version": version, "actor": "甲"}, nil)
	if code != http.StatusOK {
		t.Fatalf("提交失败: %d", code)
	}
	// 用旧版本再提交 → 409 STATE_CONFLICT
	code, resp, _ = httpDo(t, "POST", fmt.Sprintf("%s/api/v1/tickets/%d/approve", ts.URL, id),
		map[string]any{"version": version, "actor": "长"}, nil)
	if code != http.StatusConflict {
		t.Fatalf("过期版本必须 409, 实际 %d", code)
	}
	errObj := resp["error"].(map[string]any)
	if errObj["code"] != domain.CodeStateConflict {
		t.Fatalf("期望 STATE_CONFLICT, 实际 %v", errObj["code"])
	}
}

// TestStablePagination 稳定分页：按主键升序、不重不漏、翻页期间新增不影响已翻页。
func TestStablePagination(t *testing.T) {
	s := newStack(t)
	ts := s.newHTTP(t)

	// 先建 12 条
	for i := 1; i <= 12; i++ {
		code, resp, _ := httpDo(t, "POST", ts.URL+"/api/v1/lines", map[string]any{
			"code": fmt.Sprintf("L-%03d", i), "name": "线路", "voltage_level": "220kV",
		}, nil)
		if code != http.StatusCreated {
			t.Fatalf("创建失败: %v", resp)
		}
	}

	var seen []int64
	cursor := ""
	for {
		url := ts.URL + "/api/v1/lines?limit=5"
		if cursor != "" {
			url += "&cursor=" + cursor
		}
		_, page, _ := httpDo(t, "GET", url, nil, nil)
		for _, it := range page["items"].([]any) {
			seen = append(seen, int64(it.(map[string]any)["id"].(float64)))
		}
		// 翻两页后插入新数据，已翻页内容不受影响
		if len(seen) == 10 {
			httpDo(t, "POST", ts.URL+"/api/v1/lines", map[string]any{
				"code": "L-NEW", "name": "新增", "voltage_level": "220kV",
			}, nil)
		}
		if page["has_more"].(bool) {
			cursor = page["next_cursor"].(string)
			continue
		}
		break
	}
	if len(seen) != 13 {
		t.Fatalf("应翻完全部 13 条, 实际 %d", len(seen))
	}
	for i := 1; i < len(seen); i++ {
		if seen[i] <= seen[i-1] {
			t.Fatalf("分页必须主键严格递增: %v", seen)
		}
	}
}

// TestUnifiedError 统一错误格式。
func TestUnifiedError(t *testing.T) {
	s := newStack(t)
	ts := s.newHTTP(t)

	code, resp, _ := httpDo(t, "GET", ts.URL+"/api/v1/lines/999", nil, nil)
	if code != http.StatusNotFound {
		t.Fatalf("期望 404, 实际 %d", code)
	}
	errObj, ok := resp["error"].(map[string]any)
	if !ok || errObj["code"] != domain.CodeNotFound || errObj["message"] == "" {
		t.Fatalf("统一错误格式不正确: %v", resp)
	}

	// 健康检查
	code, resp, _ = httpDo(t, "GET", ts.URL+"/healthz", nil, nil)
	if code != http.StatusOK || resp["status"] != "ok" {
		t.Fatalf("健康检查异常: %d %v", code, resp)
	}
}
