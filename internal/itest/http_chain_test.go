package itest

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// TestHTTPFullChain HTTP 层完整业务链路由验证。
func TestHTTPFullChain(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ts := s.newHTTP(t)
	base := ts.URL + "/api/v1"
	post := func(path string, body any) (int, map[string]any) {
		code, resp, _ := httpDo(t, "POST", base+path, body, nil)
		return code, resp
	}

	// 观测（低于阈值，不产生预警干扰）
	code, resp := post("/observations", map[string]any{
		"station_id": f.StationID, "section_id": f.Section1,
		"observed_at":  testBase.Format(time.RFC3339),
		"thickness_mm": 8, "temperature_c": -2, "wind_ms": 4, "humidity_pct": 80,
	})
	if code != http.StatusCreated {
		t.Fatalf("观测失败: %d %v", code, resp)
	}

	// 申报 → 提交 → 审批
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	code, resp = post("/tickets", map[string]any{
		"ticket_no": "T-HTTP-1", "line_id": f.LineID, "circuit_id": f.CircuitID,
		"device_id": f.DeviceID, "applicant": "甲",
		"window_start": ws.Format(time.RFC3339), "window_end": we.Format(time.RFC3339),
	})
	if code != http.StatusCreated {
		t.Fatalf("申报失败: %d %v", code, resp)
	}
	tid := int64(resp["id"].(float64))
	ver := int64(resp["version"].(float64))

	code, resp = post(fmt.Sprintf("/tickets/%d/submit", tid), map[string]any{"version": ver, "actor": "甲"})
	if code != http.StatusOK {
		t.Fatalf("提交失败: %d %v", code, resp)
	}
	ver = int64(resp["version"].(float64))
	code, resp = post(fmt.Sprintf("/tickets/%d/approve", tid), map[string]any{"version": ver, "actor": "长"})
	if code != http.StatusOK {
		t.Fatalf("审批失败: %d %v", code, resp)
	}
	ver = int64(resp["version"].(float64))

	// 措施 ×4 并确认
	var measureIDs []int64
	var measureVers []int64
	for _, secID := range []int64{f.Section1, f.Section2} {
		for _, mtype := range []string{"isolation", "grounding"} {
			code, resp = post(fmt.Sprintf("/tickets/%d/measures", tid), map[string]any{
				"section_id": secID, "type": mtype, "applied_by": "乙",
				"effective_from":  ws.Add(-time.Minute).Format(time.RFC3339),
				"effective_until": we.Format(time.RFC3339),
			})
			if code != http.StatusCreated {
				t.Fatalf("布置措施失败: %d %v", code, resp)
			}
			measureIDs = append(measureIDs, int64(resp["id"].(float64)))
			measureVers = append(measureVers, int64(resp["version"].(float64)))
		}
	}
	for i, mid := range measureIDs {
		code, resp = post(fmt.Sprintf("/measures/%d/confirm", mid),
			map[string]any{"version": measureVers[i], "confirmed_by": "丙"})
		if code != http.StatusOK {
			t.Fatalf("确认措施失败: %d %v", code, resp)
		}
	}

	// 启用 → 封存
	code, resp = post(fmt.Sprintf("/tickets/%d/activate", tid), map[string]any{"version": ver, "actor": "长"})
	if code != http.StatusOK {
		t.Fatalf("启用失败: %d %v", code, resp)
	}
	ver = int64(resp["version"].(float64))
	code, resp = post(fmt.Sprintf("/tickets/%d/seal", tid), map[string]any{"version": ver, "actor": "长"})
	if code != http.StatusCreated {
		t.Fatalf("封存失败: %d %v", code, resp)
	}
	batchID := int64(resp["id"].(float64))
	batchVer := int64(resp["version"].(float64))

	// 读数 → 复测封存
	s.Clk.Advance(3 * time.Hour)
	for i, secID := range []int64{f.Section1, f.Section2} {
		code, resp = post(fmt.Sprintf("/batches/%d/readings", batchID), map[string]any{
			"section_id":   secID,
			"measured_at":  testBase.Add(2*time.Hour + time.Duration(i)*30*time.Minute).Format(time.RFC3339),
			"thickness_mm": 1.0, "measured_by": "丁",
		})
		if code != http.StatusCreated {
			t.Fatalf("读数失败: %d %v", code, resp)
		}
	}
	code, resp = post(fmt.Sprintf("/batches/%d/seal", batchID), map[string]any{"version": batchVer, "actor": "长"})
	if code != http.StatusOK {
		t.Fatalf("复测封存失败: %d %v", code, resp)
	}

	// 复电申请 → 复核签发
	code, resp = post(fmt.Sprintf("/batches/%d/restorations", batchID), map[string]any{"applicant": "戊"})
	if code != http.StatusCreated {
		t.Fatalf("复电申请失败: %d %v", code, resp)
	}
	rid := int64(resp["id"].(float64))
	rver := int64(resp["version"].(float64))
	code, resp = post(fmt.Sprintf("/restorations/%d/review", rid),
		map[string]any{"version": rver, "reviewer": "己", "approve": true})
	if code != http.StatusOK {
		t.Fatalf("复核失败: %d %v", code, resp)
	}
	permit, ok := resp["permit"].(map[string]any)
	if !ok || permit["status"] != "issued" {
		t.Fatalf("许可未签发: %v", resp)
	}

	// 复电前置条件缺口应为空
	_, gaps, _ := httpDo(t, "GET", base+"/queries/restoration-gaps", nil, nil)
	if items := gaps["items"].([]any); len(items) != 0 {
		t.Fatalf("放行后不应有缺口: %v", items)
	}
}
