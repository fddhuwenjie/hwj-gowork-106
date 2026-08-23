package itest

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"icesvc/internal/domain"
)

// TestObservationLevelFrozenHTTP 切换规则后经 HTTP 查询历史观测，
// 等级必须保持入库时刻值；分页与多区段均不受影响。
func TestObservationLevelFrozenHTTP(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t) // v1：warn=10, alarm=20, max_wind=15
	ts := s.newHTTP(t)
	base := ts.URL + "/api/v1"

	httpGet := func(t *testing.T, path string) (int, map[string]any) {
		t.Helper()
		code, resp, _ := httpDo(t, "GET", base+path, nil, nil)
		return code, resp
	}

	// v1 下 12mm → warn
	old, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1, ObservedAt: testBase,
		ThicknessMM: 12, TemperatureC: -3, WindMS: 4, HumidityPct: 88,
	}, "tester")
	if err != nil {
		t.Fatalf("记录历史观测失败: %v", err)
	}
	if old.Level != domain.LevelWarn {
		t.Fatalf("v1 下 12mm 期望 warn, 实际 %s", old.Level)
	}

	// 切换到 v2：warn=15（同 12mm 在 v2 下应为 none）
	v2, err := s.Rules.Create(chainCtx, &domain.RuleVersion{
		VersionNo: "v2-http", WarnThicknessMM: 15, AlarmThicknessMM: 25,
		GrowthRateMMPerH: 2, MaxWindMS: 15, SafeThicknessMM: 5, CreatedBy: "tester",
	}, "tester")
	if err != nil {
		t.Fatalf("建档 v2 失败: %v", err)
	}
	if _, err := s.Rules.Enable(chainCtx, v2.ID, "tester"); err != nil {
		t.Fatalf("启用 v2 失败: %v", err)
	}

	// v2 下上报同 12mm 新观测 → none（证明新规则对新观测生效）
	fresh, err := s.Observations.Record(chainCtx, &domain.Observation{
		StationID: f.StationID, SectionID: f.Section1, ObservedAt: testBase.Add(time.Hour),
		ThicknessMM: 12, TemperatureC: -3, WindMS: 4, HumidityPct: 88,
	}, "tester")
	if err != nil {
		t.Fatalf("记录新观测失败: %v", err)
	}
	if fresh.Level != domain.LevelNone {
		t.Fatalf("v2 下 12mm 期望 none, 实际 %s", fresh.Level)
	}

	// HTTP 分页查询：历史 warn 不被篡改为 none，新观测保持 none
	code, resp := httpGet(t, "/observations?section_id="+itoa(f.Section1)+"&limit=100")
	if code != http.StatusOK {
		t.Fatalf("查询观测失败: %d %v", code, resp)
	}
	items := resp["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("期望 2 条观测, 实际 %d", len(items))
	}
	levels := map[int64]string{}
	for _, raw := range items {
		m := raw.(map[string]any)
		levels[int64(m["id"].(float64))] = m["level"].(string)
	}
	if levels[old.ID] != domain.LevelWarn {
		t.Fatalf("HTTP 历史观测等级被新规则篡改：期望 warn, 实际 %q", levels[old.ID])
	}
	if levels[fresh.ID] != domain.LevelNone {
		t.Fatalf("HTTP 新观测等级不正确：期望 none, 实际 %q", levels[fresh.ID])
	}

	// 再次切换回 v1（规则来回切换后历史值仍须稳定）
	if _, err := s.Rules.Enable(chainCtx, f.RuleID, "tester"); err != nil {
		t.Fatalf("切回 v1 失败: %v", err)
	}
	_, resp = httpGet(t, "/observations?section_id="+itoa(f.Section1)+"&limit=100")
	items = resp["items"].([]any)
	levels = map[int64]string{}
	for _, raw := range items {
		m := raw.(map[string]any)
		levels[int64(m["id"].(float64))] = m["level"].(string)
	}
	if levels[old.ID] != domain.LevelWarn {
		t.Fatalf("切回 v1 后历史观测等级不稳定：期望 warn, 实际 %q", levels[old.ID])
	}
	if levels[fresh.ID] != domain.LevelNone {
		t.Fatalf("切回 v1 后 v2 时期观测等级不稳定：期望 none, 实际 %q", levels[fresh.ID])
	}
}

// itoa 整数转字符串。
func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
