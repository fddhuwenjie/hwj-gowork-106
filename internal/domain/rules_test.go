package domain

import (
	"testing"
	"time"
)

// TestTransitions 状态转换表。
func TestTransitions(t *testing.T) {
	cases := []struct {
		entity, from, to string
		ok               bool
	}{
		{"ticket", TicketDraft, TicketSubmitted, true},
		{"ticket", TicketDraft, TicketCancelled, true},
		{"ticket", TicketSubmitted, TicketApproved, true},
		{"ticket", TicketSubmitted, TicketCancelled, true},
		{"ticket", TicketApproved, TicketIsolated, true},
		{"ticket", TicketApproved, TicketCancelled, true},
		{"ticket", TicketIsolated, TicketExecuting, true},
		{"ticket", TicketExecuting, TicketSealed, true},
		{"ticket", TicketSealed, TicketClosed, true},
		// 已开始的作业不可撤销：执行中及之后不得回退到 cancelled。
		{"ticket", TicketIsolated, TicketCancelled, false},
		{"ticket", TicketExecuting, TicketCancelled, false},
		{"ticket", TicketSealed, TicketCancelled, false},
		{"ticket", TicketDraft, TicketClosed, false},
		{"ticket", TicketClosed, TicketDraft, false},
		{"ticket", TicketCancelled, TicketDraft, false},
		{"batch", BatchExecuting, BatchSealed, true},
		{"batch", BatchFailed, BatchSealed, true},
		{"batch", BatchCompleted, BatchExecuting, false},
		{"permit", PermitIssued, PermitRevoked, true},
		{"permit", PermitRevoked, PermitIssued, false},
		{"restoration", RestorationApplied, RestorationReleased, true},
		{"restoration", RestorationReleased, RestorationApplied, false},
		{"warning", WarningOpen, WarningAcknowledged, true},
		{"warning", WarningClosed, WarningOpen, false},
		{"rule", RuleDraft, RuleEnabled, true},
	}
	for _, c := range cases {
		if got := CanTransition(c.entity, c.from, c.to); got != c.ok {
			t.Errorf("%s %s→%s = %v, 期望 %v", c.entity, c.from, c.to, got, c.ok)
		}
	}
	if err := EnsureTransition("ticket", TicketDraft, TicketClosed); err == nil {
		t.Errorf("非法转换必须返回错误")
	}
}

// TestWindowsOverlap 窗口重叠语义（左闭右开）。
func TestWindowsOverlap(t *testing.T) {
	base := time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC)
	h := time.Hour
	cases := []struct {
		s1, e1, s2, e2 time.Time
		overlap        bool
	}{
		{base, base.Add(2 * h), base.Add(2 * h), base.Add(4 * h), false}, // 首尾相接
		{base, base.Add(2 * h), base.Add(h), base.Add(3 * h), true},      // 部分重叠
		{base, base.Add(4 * h), base.Add(h), base.Add(2 * h), true},      // 包含
		{base.Add(4 * h), base.Add(5 * h), base, base.Add(2 * h), false}, // 完全在前
		{base, base.Add(2 * h), base, base.Add(2 * h), true},             // 完全相同
	}
	for i, c := range cases {
		if got := WindowsOverlap(c.s1, c.e1, c.s2, c.e2); got != c.overlap {
			t.Errorf("用例 %d: 期望 %v, 实际 %v", i, c.overlap, got)
		}
	}
}

// TestAdjacent 相邻互感判定。
func TestAdjacent(t *testing.T) {
	a := Section{ID: 1, LineID: 1, SeqNo: 3}
	if !Adjacent(a, Section{ID: 2, LineID: 1, SeqNo: 4}) {
		t.Errorf("序号相邻应为互感区段")
	}
	if Adjacent(a, Section{ID: 3, LineID: 1, SeqNo: 6}) {
		t.Errorf("序号相差 3 不应互感")
	}
	if Adjacent(a, Section{ID: 4, LineID: 2, SeqNo: 4}) {
		t.Errorf("不同线路不应互感")
	}
}

// TestGrowingTrend 连续增长趋势。
func TestGrowingTrend(t *testing.T) {
	mk := func(thick ...float64) []Observation {
		out := make([]Observation, len(thick))
		for i, v := range thick {
			out[i] = Observation{ThicknessMM: v}
		}
		return out
	}
	if !IsGrowingTrend(mk(1, 2, 3), 3) {
		t.Errorf("严格递增应判定为增长")
	}
	if IsGrowingTrend(mk(1, 2, 2), 3) {
		t.Errorf("持平不算增长")
	}
	if IsGrowingTrend(mk(1, 3, 2), 3) {
		t.Errorf("回落不算增长")
	}
	if IsGrowingTrend(mk(5, 6), 3) {
		t.Errorf("样本不足不算增长")
	}
}

// TestMeasureCoversWindow 措施窗口覆盖判定。
func TestMeasureCoversWindow(t *testing.T) {
	base := time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC)
	ws, we := base.Add(time.Hour), base.Add(3*time.Hour)
	m := Measure{EffectiveFrom: ws, EffectiveUntil: we}
	if !m.CoversWindow(ws, we) {
		t.Errorf("边界相等应覆盖")
	}
	m.EffectiveUntil = we.Add(-time.Second)
	if m.CoversWindow(ws, we) {
		t.Errorf("提前失效不应覆盖")
	}
	m = Measure{EffectiveFrom: ws.Add(time.Second), EffectiveUntil: we.Add(time.Hour)}
	if m.CoversWindow(ws, we) {
		t.Errorf("晚生效不应覆盖")
	}
}

// TestDeviceCovers 设备能力校核。
func TestDeviceCovers(t *testing.T) {
	line := &Line{Code: "L1", VoltageLevel: "500kV"}
	sections := []Section{{LengthKM: 8}, {LengthKM: 7}}
	d := &Device{Status: StatusActive, VoltageLevel: "500kV", MaxLengthKM: 20, MaxSections: 2}
	if err := CheckCovers(d, line, sections); err != nil {
		t.Errorf("能力覆盖应通过: %v", err)
	}
	d.MaxLengthKM = 10
	if err := CheckCovers(d, line, sections); err == nil {
		t.Errorf("长度不足必须拒绝")
	}
	d.MaxLengthKM = 20
	d.MaxSections = 1
	if err := CheckCovers(d, line, sections); err == nil {
		t.Errorf("区段数不足必须拒绝")
	}
	d.MaxSections = 2
	d.VoltageLevel = "220kV"
	if err := CheckCovers(d, line, sections); err == nil {
		t.Errorf("电压等级不符必须拒绝")
	}
}

// TestReadingsAnalysis 读数覆盖与达标分析。
func TestReadingsAnalysis(t *testing.T) {
	sectionIDs := []int64{1, 2, 3}
	readings := []Reading{
		{SectionID: 1, Seq: 1, ThicknessMM: 3},
		{SectionID: 2, Seq: 2, ThicknessMM: 8},
	}
	if missing := MissingSections(sectionIDs, readings); len(missing) != 1 || missing[0] != 3 {
		t.Errorf("缺失区段判定错误: %v", missing)
	}
	if bad := UnqualifiedSections(readings, 5); len(bad) != 1 || bad[0] != 2 {
		t.Errorf("超标区段判定错误: %v", bad)
	}
	if gaps := RestorationReady(sectionIDs, readings, 5, 0); len(gaps) != 2 {
		t.Errorf("应存在 2 类缺口: %v", gaps)
	}
	if gaps := RestorationReady(sectionIDs, readings, 5, 1); len(gaps) != 3 {
		t.Errorf("含未闭环预警应存在 3 类缺口: %v", gaps)
	}
}

// TestEvaluateLevel 覆冰等级评估。
func TestEvaluateLevel(t *testing.T) {
	rule := &RuleVersion{WarnThicknessMM: 10, AlarmThicknessMM: 20, MaxWindMS: 15}
	if lv := EvaluateLevel(rule, 5, 3); lv != LevelNone {
		t.Errorf("低于阈值应为 none")
	}
	if lv := EvaluateLevel(rule, 12, 3); lv != LevelWarn {
		t.Errorf("达预警阈值应为 warn")
	}
	if lv := EvaluateLevel(rule, 25, 3); lv != LevelAlarm {
		t.Errorf("达告警阈值应为 alarm")
	}
	if lv := EvaluateLevel(rule, 5, 20); lv != LevelAlarm {
		t.Errorf("风速超限应为 alarm")
	}
	if lv := EvaluateLevel(nil, 25, 3); lv != LevelNone {
		t.Errorf("无启用规则应为 none")
	}
}
