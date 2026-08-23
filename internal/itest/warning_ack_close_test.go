package itest

import (
	"fmt"
	"net/http"
	"testing"

	"icesvc/internal/domain"
)

// TestWarningAckThenClose 复现：已确认预警闭环失败。
// 运检人员先确认（ack）一条覆冰预警，风险处理完成后再执行闭环（close），
// 系统返回状态转换不允许，预警一直停在 acknowledged。
// 预期：acknowledged 与 open 一样都应能正常转为 closed 并记录闭环时间。
func TestWarningAckThenClose(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)

	// 1. 厚覆冰观测 → 预警扫描生成告警
	if _, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1,
		ObservedAt: testBase, ThicknessMM: 25, TemperatureC: -4, WindMS: 6, HumidityPct: 90,
	}, "tester"); err != nil {
		t.Fatalf("记录观测失败: %v", err)
	}
	if created, err := s.Warnings.ScanOnce(chainCtx); err != nil || created != 1 {
		t.Fatalf("预警扫描异常: created=%d err=%v", created, err)
	}
	warnings, err := s.Warnings.List(chainCtx, domain.WarningOpen, 0, 0, 10)
	if err != nil || len(warnings) != 1 {
		t.Fatalf("期望 1 条 open 预警, 实际 %d (err=%v)", len(warnings), err)
	}
	w := warnings[0]

	// 2. 运检人员确认预警
	if _, err := s.Warnings.Ack(chainCtx, w.ID, "运检员"); err != nil {
		t.Fatalf("确认预警失败: %v", err)
	}
	wp, err := s.Repos.Warnings.Get(chainCtx, w.ID)
	if err != nil {
		t.Fatalf("读取预警失败: %v", err)
	}
	w = *wp
	if w.Status != domain.WarningAcknowledged {
		t.Fatalf("期望 acknowledged, 实际 %s", w.Status)
	}

	// 3. 风险处理完成后再执行闭环 —— 修复前此处复现失败
	w2, err := s.Warnings.Close(chainCtx, w.ID, "运检员")
	if err != nil {
		t.Fatalf("已确认预警闭环失败（应当允许 acknowledged→closed）: %v", err)
	}
	if w2.Status != domain.WarningClosed {
		t.Fatalf("期望 closed, 实际 %s", w2.Status)
	}
	if w2.ClosedAt == nil {
		t.Fatalf("闭环后应记录闭环时间")
	}

	// 4. 终态与查询校验
	closed, err := s.Warnings.List(chainCtx, domain.WarningClosed, 0, 0, 10)
	if err != nil {
		t.Fatalf("查询 closed 预警失败: %v", err)
	}
	if len(closed) != 1 || closed[0].ID != w.ID {
		t.Fatalf("期望 1 条 closed 预警且 ID 匹配, 实际 %d (id=%d)", len(closed), closed[0].ID)
	}
	open, _ := s.Warnings.List(chainCtx, domain.WarningOpen, 0, 0, 10)
	if len(open) != 0 {
		t.Fatalf("闭环后不应再有 open 预警, 实际 %d", len(open))
	}
	ack, _ := s.Warnings.List(chainCtx, domain.WarningAcknowledged, 0, 0, 10)
	if len(ack) != 0 {
		t.Fatalf("闭环后不应再有 acknowledged 预警, 实际 %d", len(ack))
	}
}

// TestWarningAckThenCloseHTTP 端到端复现（HTTP 层）：
// 运检人员经 POST /warnings/{id}/ack 确认、再经 POST /warnings/{id}/close 闭环，
// 并校验闭环后状态与查询结果。
func TestWarningAckThenCloseHTTP(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ts := s.newHTTP(t)
	base := ts.URL + "/api/v1"
	actorHdr := map[string]string{"X-Actor": "运检员"}

	// 厚覆冰观测 → 预警扫描生成告警
	if _, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1,
		ObservedAt: testBase, ThicknessMM: 25, TemperatureC: -4, WindMS: 6, HumidityPct: 90,
	}, "tester"); err != nil {
		t.Fatalf("记录观测失败: %v", err)
	}
	if _, err := s.Warnings.ScanOnce(chainCtx); err != nil {
		t.Fatalf("预警扫描失败: %v", err)
	}

	// 查询 open 预警，拿到 id
	_, list, _ := httpDo(t, "GET", base+"/warnings?status=open&limit=10", nil, nil)
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("期望 1 条 open 预警, 实际 %d", len(items))
	}
	w := items[0].(map[string]any)
	id := int64(w["id"].(float64))
	if w["status"] != domain.WarningOpen {
		t.Fatalf("期望 open, 实际 %v", w["status"])
	}

	// 确认预警
	code, resp, _ := httpDo(t, "POST", base+fmt.Sprintf("/warnings/%d/ack", id), nil, actorHdr)
	if code != http.StatusOK {
		t.Fatalf("确认失败: %d %v", code, resp)
	}
	if resp["status"] != domain.WarningAcknowledged {
		t.Fatalf("期望 acknowledged, 实际 %v", resp["status"])
	}
	if resp["closed_at"] != nil {
		t.Fatalf("确认阶段不应有闭环时间, 实际 %v", resp["closed_at"])
	}

	// 闭环（修复前返回 409/422）
	code, resp, _ = httpDo(t, "POST", base+fmt.Sprintf("/warnings/%d/close", id), nil, actorHdr)
	if code != http.StatusOK {
		t.Fatalf("已确认预警闭环失败（应当允许 acknowledged→closed）: %d %v", code, resp)
	}
	if resp["status"] != domain.WarningClosed {
		t.Fatalf("期望 closed, 实际 %v", resp["status"])
	}
	if resp["closed_at"] == nil {
		t.Fatalf("闭环后应记录闭环时间")
	}

	// 终态查询：closed 命中且 open/acknowledged 为空
	_, closed, _ := httpDo(t, "GET", base+"/warnings?status=closed&limit=10", nil, nil)
	if cl := closed["items"].([]any); len(cl) != 1 || int64(cl[0].(map[string]any)["id"].(float64)) != id {
		t.Fatalf("期望 1 条 closed 且 ID 匹配, 实际 %v", closed["items"])
	}
	_, openPage, _ := httpDo(t, "GET", base+"/warnings?status=open&limit=10", nil, nil)
	if op := openPage["items"].([]any); len(op) != 0 {
		t.Fatalf("闭环后不应再有 open 预警, 实际 %d", len(op))
	}
	_, ackPage, _ := httpDo(t, "GET", base+"/warnings?status=acknowledged&limit=10", nil, nil)
	if ak := ackPage["items"].([]any); len(ak) != 0 {
		t.Fatalf("闭环后不应再有 acknowledged 预警, 实际 %d", len(ak))
	}
}
