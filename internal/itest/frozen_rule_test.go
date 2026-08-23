package itest

import (
	"testing"
	"time"

	"icesvc/internal/domain"
	"icesvc/internal/service"
)

// TestFrozenRuleVersionAfterStricterEnable 复现并核对一致性：
// 批次按安全厚度 5mm 封存后，管理员启用安全厚度 3mm 的新版本。
// 旧批次已有 4mm 复测读数（按自身冻结的 5mm 规则本应达标），
// 修复前被未完成查询标为超标且 Finish 无法完成封存。
// 历史批次应始终按自身冻结的规则版本判断，且查询与完成操作结果一致。
func TestFrozenRuleVersionAfterStricterEnable(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t) // 启用规则 safe=5mm（v1）

	// 构造 executing 批次（快照冻结 v1 规则）
	batch, _ := chainToExecutingBatch(t, s, f)
	if batch.RuleVersionID != f.RuleID {
		t.Fatalf("批次应冻结旧规则 v1, 实际 rule_version_id=%d", batch.RuleVersionID)
	}

	// 旧批次追加 4mm 复测读数：按冻结的 5mm 规则达标（4 <= 5）
	s.Clk.Advance(time.Hour)
	for i, secID := range []int64{f.Section1, f.Section2} {
		if _, err := s.Batches.AddReading(chainCtx, batch.ID, &domain.Reading{
			SectionID: secID, MeasuredAt: testBase.Add(2*time.Hour + time.Duration(i)*30*time.Minute),
			ThicknessMM: 4, MeasuredBy: "巡检丁",
		}, "tester"); err != nil {
			t.Fatalf("追加读数失败: %v", err)
		}
	}

	// 此时（仍为 v1）未完成查询不应含本批次的超标区段
	assertUnfinishedCount(t, s, batch.ID, 0, "v1 下 4mm 读数应达标")

	// 管理员启用更严格的新版本 safe=3mm（v2）
	rule2, err := s.Rules.Create(chainCtx, &domain.RuleVersion{
		VersionNo: "v2", WarnThicknessMM: 8, AlarmThicknessMM: 16,
		GrowthRateMMPerH: 2, MaxWindMS: 15, SafeThicknessMM: 3, CreatedBy: "admin",
	}, "admin")
	if err != nil {
		t.Fatalf("新建规则 v2 失败: %v", err)
	}
	if _, err := s.Rules.Enable(chainCtx, rule2.ID, "admin"); err != nil {
		t.Fatalf("启用规则 v2 失败: %v", err)
	}

	// 历史批次应按自身冻结的 5mm 规则判断：4mm 仍达标。
	// 查询不得标超标（不得套用 3mm 新规则）。
	assertUnfinishedCount(t, s, batch.ID, 0,
		"启用 v2 后历史批次 4mm 读数应仍达标（按冻结的 5mm 规则）")

	// 完成封存：应成功（按冻结规则达标），不应被新规则阻塞。
	// 查询结果与完成操作结果必须一致：查询不超标 → Finish 必须成功。
	if _, err := s.Batches.Finish(chainCtx, batch.ID, batch.Version, "调度长"); err != nil {
		t.Fatalf("完成封存应成功（按冻结的 5mm 规则 4mm 达标），实际失败: %v", err)
	}
}

// TestFrozenRuleVersionAfterLenientEnable 核对反向一致性：
// 批次按安全厚度 5mm 封存，存在 6mm 超标读数（按冻结规则不达标），
// 随后管理员启用更宽松的 safe=7mm 新版本。
// 修复前宽松新规则会让查询误判为达标、Finish 误放行。
// 历史批次仍应按冻结的 5mm 规则判断：查询标超标且 Finish 必须失败。
func TestFrozenRuleVersionAfterLenientEnable(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t) // 启用规则 safe=5mm（v1）

	batch, _ := chainToExecutingBatch(t, s, f)
	s.Clk.Advance(time.Hour)
	// 6mm 复测读数：按冻结的 5mm 规则超标（6 > 5）
	for i, secID := range []int64{f.Section1, f.Section2} {
		if _, err := s.Batches.AddReading(chainCtx, batch.ID, &domain.Reading{
			SectionID: secID, MeasuredAt: testBase.Add(2*time.Hour + time.Duration(i)*30*time.Minute),
			ThicknessMM: 6, MeasuredBy: "巡检丁",
		}, "tester"); err != nil {
			t.Fatalf("追加读数失败: %v", err)
		}
	}

	// 启用更宽松的新版本 safe=7mm（v2）
	rule2, err := s.Rules.Create(chainCtx, &domain.RuleVersion{
		VersionNo: "v2", WarnThicknessMM: 8, AlarmThicknessMM: 16,
		GrowthRateMMPerH: 2, MaxWindMS: 15, SafeThicknessMM: 7, CreatedBy: "admin",
	}, "admin")
	if err != nil {
		t.Fatalf("新建规则 v2 失败: %v", err)
	}
	if _, err := s.Rules.Enable(chainCtx, rule2.ID, "admin"); err != nil {
		t.Fatalf("启用规则 v2 失败: %v", err)
	}

	// 历史批次应按冻结的 5mm 规则判断：6mm 仍超标。
	// 查询必须标超标（不得套用 7mm 新规则放行）。
	assertUnfinishedCount(t, s, batch.ID, 2,
		"启用更宽松的 v2 后历史批次 6mm 读数应仍超标（按冻结的 5mm 规则）")

	// 完成封存：应失败（按冻结规则超标）。
	// 查询结果与完成操作结果必须一致：查询标超标 → Finish 必须失败。
	if _, err := s.Batches.Finish(chainCtx, batch.ID, batch.Version, "调度长"); err == nil {
		t.Fatalf("完成封存应失败（按冻结的 5mm 规则 6mm 超标），实际成功（错误套用了 7mm 新规则）")
	} else if de, ok := err.(*domain.Error); !ok || de.Code != domain.CodeRuleViolation {
		t.Fatalf("期望 RULE_VIOLATION, 实际 %v", err)
	}
}

// assertUnfinishedCount 断言未完成查询中属于指定批次的条目数，并校验原因均为超标。
func assertUnfinishedCount(t *testing.T, s *stack, batchID int64, want int, msg string) {
	t.Helper()
	unfinished, err := s.Queries.UnfinishedSections(chainCtx)
	if err != nil {
		t.Fatalf("未完成查询失败: %v", err)
	}
	var got []service.UnfinishedSectionItem
	for _, it := range unfinished {
		if it.BatchID == batchID {
			got = append(got, it)
		}
	}
	if len(got) != want {
		t.Fatalf("%s：期望 %d 条未完成，实际 %d 条: %+v", msg, want, len(got), got)
	}
	for _, it := range got {
		if it.Reason != "unqualified-reading" {
			t.Fatalf("%s：未完成原因期望 unqualified-reading，实际 %s", msg, it.Reason)
		}
	}
}
