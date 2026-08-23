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
