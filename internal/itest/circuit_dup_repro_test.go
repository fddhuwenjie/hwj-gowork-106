package itest

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"icesvc/internal/domain"
)

// TestCircuitDuplicateSectionReproduce 回归：创建导线回路时 section_ids 重复填写同一区段，
// 必须在写入前拒绝（VALIDATION），且不得在库中留下任何部分数据，失败请求也不得出现在回路列表中。
//
// 历史缺陷：CreateCircuit 未用事务包裹写入，CircuitRepo.Create 先提交回路行再逐条写
// circuit_sections，第二次遇到重复时返回 CONFLICT 却已留下回路行与首条区段关系（部分提交）；
// 同时 ListByLine 在外层 rows 未关闭期间嵌套 SectionIDs 查询，与 SetMaxOpenConns(1)
// 自锁导致回路列表挂起。本用例一并覆盖三条不变量。
func TestCircuitDuplicateSectionReproduce(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ctx := chainCtx

	// 重复填写同一区段 [S01, S01]
	_, err := s.Topology.CreateCircuit(ctx, f.LineID, &domain.Circuit{
		Code: "C-DUP", Name: "重复区段回路", SectionIDs: []int64{f.Section1, f.Section1},
	}, "tester")

	// 1) 必须在写入前被拒绝
	if err == nil {
		t.Fatalf("重复区段必须在写入前被拒绝")
	}
	var de *domain.Error
	if !errors.As(err, &de) {
		t.Fatalf("应返回领域错误, 实际 %T: %v", err, err)
	}
	if de.Code != domain.CodeValidation {
		t.Fatalf("期望 VALIDATION（写入前拒绝）, 实际 %s", de.Code)
	}

	// 2) 失败请求不得在库中留下任何部分数据
	var n int
	if err := s.Store.DB().QueryRow(`SELECT count(*) FROM circuits WHERE code='C-DUP'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("失败请求不得在 circuits 表留下部分回路记录, 实际残留 %d 条", n)
	}
	var m int
	if err := s.Store.DB().QueryRow(`SELECT count(*) FROM circuit_sections`).Scan(&m); err != nil {
		t.Fatal(err)
	}
	// setupFixture 已建回路 C1，含 2 个区段关系；失败请求不得新增任何关系
	if m != 2 {
		t.Fatalf("失败请求不得在 circuit_sections 留下部分区段关系, 期望 2, 实际 %d", m)
	}

	// 3) 失败请求不得出现在回路列表中；且回路列表本身可正常返回（含合法回路 C1）
	circuits, err := s.Topology.ListCircuits(ctx, f.LineID)
	if err != nil {
		t.Fatalf("回路列表查询失败: %v", err)
	}
	if len(circuits) != 1 || circuits[0].Code != "C1" {
		t.Fatalf("回路列表应仅含合法回路 C1, 实际 %+v", circuits)
	}
	for _, c := range circuits {
		if c.Code == "C-DUP" {
			t.Fatalf("失败请求不得出现在回路列表中, 但残留: %+v", c)
		}
	}
}

// TestCircuitDuplicateSectionHTTP HTTP 层回归：重复 section_ids 返回 400 且不残留。
func TestCircuitDuplicateSectionHTTP(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ts := s.newHTTP(t)
	circuitsURL := fmt.Sprintf("%s/api/v1/lines/%d/circuits", ts.URL, f.LineID)

	code, resp, _ := httpDo(t, "POST", circuitsURL, map[string]any{
		"code": "C-DUP-HTTP", "name": "重复区段回路",
		"section_ids": []int64{f.Section1, f.Section1},
	}, nil)

	// 写入前拒绝 → 400 Bad Request
	if code != http.StatusBadRequest {
		t.Fatalf("期望 400, 实际 %d %v", code, resp)
	}
	errObj, ok := resp["error"].(map[string]any)
	if !ok || errObj["code"] != domain.CodeValidation {
		t.Fatalf("期望 VALIDATION, 实际 %v", resp)
	}

	// 失败请求不得出现在回路列表中
	_, page, _ := httpDo(t, "GET", circuitsURL, nil, nil)
	items := page["items"].([]any)
	for _, it := range items {
		if it.(map[string]any)["code"] == "C-DUP-HTTP" {
			t.Fatalf("失败请求不得出现在回路列表中: %v", it)
		}
	}
}
