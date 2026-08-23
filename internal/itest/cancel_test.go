package itest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestCancelApprovedTicket 复现并验证：审批通过但尚未开始执行的作业票可撤销。
//
// 触发场景：调度员审批通过一张作业票后发现窗口需取消，通过撤销操作应安全转为
// cancelled 并保留审计。当前流程因转换表缺少 approved→cancelled 与 Cancel 主动拒绝
// 而返回 STATE_ILLEGAL，无法取消。
func TestCancelApprovedTicket(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ctx := chainCtx

	// 申报 → 提交 → 审批（尚未作业启用，处于 approved）
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	tk := makeTicket(t, s, f, "T-CANCEL-1", ws, we)
	tk, err := s.Tickets.Approve(ctx, tk.ID, tk.Version, "调度长")
	if err != nil {
		t.Fatalf("审批失败: %v", err)
	}
	if tk.Status != domain.TicketApproved {
		t.Fatalf("期望 approved, 实际 %s", tk.Status)
	}

	// 撤销前已布置并确认隔离+接地措施，验证撤销后不再悬挂未释放的安全措施。
	addConfirmedMeasures(t, s, f, tk.ID, ws.Add(-time.Minute), we)

	// 撤销：修复前返回 STATE_ILLEGAL（复现失败），修复后应成功转为 cancelled。
	canceled, err := s.Tickets.Cancel(ctx, tk.ID, tk.Version, "调度长", "窗口变更取消")
	if err != nil {
		t.Fatalf("撤销已审批作业票失败: %v", err)
	}
	if canceled.Status != domain.TicketCancelled {
		t.Fatalf("期望 cancelled, 实际 %s", canceled.Status)
	}
	if canceled.Version != tk.Version+1 {
		t.Fatalf("期望版本递增为 %d, 实际 %d", tk.Version+1, canceled.Version)
	}

	// 重新读取确认已持久化
	reloaded, err := s.Tickets.Get(ctx, tk.ID)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if reloaded.Status != domain.TicketCancelled {
		t.Fatalf("重读期望 cancelled, 实际 %s", reloaded.Status)
	}

	// 审计：应写入 cancel 动作（而非通用 update），并记录撤销人与原因。
	var action, detail string
	row := s.Store.DB().QueryRowContext(ctx,
		`SELECT action, detail FROM audits WHERE entity_type='ticket' AND entity_id=? ORDER BY id DESC LIMIT 1`,
		tk.ID)
	if err := row.Scan(&action, &detail); err != nil {
		t.Fatalf("读取审计失败: %v", err)
	}
	if action != domain.AuditCancel {
		t.Fatalf("期望审计动作 %s, 实际 %s", domain.AuditCancel, action)
	}
	if !strings.Contains(detail, tk.Status) || !strings.Contains(detail, domain.TicketCancelled) {
		t.Fatalf("审计详情应记录状态转换 from/to: %s", detail)
	}
	if !strings.Contains(detail, "窗口变更取消") {
		t.Fatalf("审计详情应包含撤销原因: %s", detail)
	}

	// 已确认措施应被释放，避免撤销后悬挂未解除的安全措施。
	measures, _ := s.Measures.ListByTicket(ctx, tk.ID)
	for _, m := range measures {
		if m.Status != domain.MeasureReleased {
			t.Fatalf("撤销后措施应全部释放, 实际 %s", m.Status)
		}
	}

	// 后续查询①：撤销的票不再参与窗口冲突校核（同窗口新票审批不冲突）。
	other := makeTicket(t, s, f, "T-CANCEL-2", ws, we)
	if _, err := s.Tickets.Approve(ctx, other.ID, other.Version, "调度长"); err != nil {
		t.Fatalf("撤销后同窗口新票不应冲突: %v", err)
	}

	// 后续查询②：按 status=cancelled 分页可查到该票。
	list, err := s.Tickets.List(ctx, f.LineID, domain.TicketCancelled, 0, 10)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	found := false
	for _, tt := range list {
		if tt.ID == tk.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("按 cancelled 查询应包含已撤销票")
	}

	// 后续查询③：即将失效措施任务不应包含已撤销票的措施。
	expiring, err := s.Queries.ExpiringMeasures(ctx, 24)
	if err != nil {
		t.Fatalf("查询失效措施失败: %v", err)
	}
	for _, em := range expiring {
		if em.Measure.TicketID == tk.ID {
			t.Fatalf("已撤销票的措施不应出现在失效任务中")
		}
	}

	// 终态一致性：已 cancelled 的票不可再次撤销（转换非法）。
	if _, err := s.Tickets.Cancel(ctx, tk.ID, canceled.Version, "调度长", "重复撤销"); err == nil {
		t.Fatalf("已撤销票再次撤销必须失败")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeStateIllegal {
		t.Fatalf("期望 STATE_ILLEGAL, 实际 %v", err)
	}
}

// TestHTTPCancelApprovedTicket HTTP 层撤销已审批作业票（用户“通过撤销操作”入口）。
func TestHTTPCancelApprovedTicket(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ts := s.newHTTP(t)
	base := ts.URL + "/api/v1"
	post := func(path string, body any) (int, map[string]any) {
		code, resp, _ := httpDo(t, "POST", base+path, body, nil)
		return code, resp
	}

	// 申报 → 提交 → 审批
	ws, we := testBase.Add(time.Hour), testBase.Add(4*time.Hour)
	code, resp := post("/tickets", map[string]any{
		"ticket_no": "T-HTTP-CANCEL", "line_id": f.LineID, "circuit_id": f.CircuitID,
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

	// 撤销：修复前 409 STATE_ILLEGAL，修复后 200 且状态 cancelled。
	code, resp = post(fmt.Sprintf("/tickets/%d/cancel", tid),
		map[string]any{"version": ver, "actor": "长", "reason": "窗口取消"})
	if code != http.StatusOK {
		t.Fatalf("撤销已审批作业票应成功, 实际 %d %v", code, resp)
	}
	if resp["status"] != domain.TicketCancelled {
		t.Fatalf("期望 cancelled, 实际 %v", resp["status"])
	}

	// 已 cancelled 的票再次撤销应 409 STATE_ILLEGAL。
	newVer := int64(resp["version"].(float64))
	code, resp = post(fmt.Sprintf("/tickets/%d/cancel", tid),
		map[string]any{"version": newVer, "actor": "长", "reason": "重复撤销"})
	if code != http.StatusConflict {
		t.Fatalf("已撤销票再次撤销应 409, 实际 %d", code)
	}
	if errObj, ok := resp["error"].(map[string]any); !ok || errObj["code"] != domain.CodeStateIllegal {
		t.Fatalf("期望 STATE_ILLEGAL, 实际 %v", resp)
	}
}
