package domain

// 本文件承载跨实体的纯函数业务规则（窗口冲突、快照判定等）。

// CheckWindowConflict 校核待审批票与既有票是否窗口冲突：
// 同一回路、或覆盖区段存在同线路相邻互感关系，且窗口重叠（左闭右开）。
func CheckWindowConflict(t *Ticket, tSections []Section, other *Ticket, oSections []Section) bool {
	if !t.Overlaps(other) {
		return false
	}
	if t.CircuitID == other.CircuitID {
		return true
	}
	for _, a := range tSections {
		for _, b := range oSections {
			if Adjacent(a, b) {
				return true
			}
		}
	}
	return false
}

// ConflictingTicketStatuses 参与窗口冲突校核的票状态。
func ConflictingTicketStatuses() []string {
	return []string{TicketApproved, TicketIsolated, TicketExecuting, TicketSealed}
}

// RestorationReady 判定复电前置条件是否齐备，返回缺口清单（空表示可复电）。
// gaps 取值：missing-readings / unqualified-readings / open-warnings。
func RestorationReady(sectionIDs []int64, readings []Reading, safeMM float64, openWarnings int) []string {
	var gaps []string
	if m := MissingSections(sectionIDs, readings); len(m) > 0 {
		gaps = append(gaps, "missing-readings")
	}
	if b := UnqualifiedSections(readings, safeMM); len(b) > 0 {
		gaps = append(gaps, "unqualified-readings")
	}
	if openWarnings > 0 {
		gaps = append(gaps, "open-warnings")
	}
	return gaps
}
