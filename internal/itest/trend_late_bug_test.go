package itest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"icesvc/internal/domain"
)

// mkObs 构造一条观测。
func mkObs(stationID, sectionID int64, observedAt time.Time, thick float64) *domain.Observation {
	return &domain.Observation{
		StationID: stationID, SectionID: sectionID,
		ObservedAt:   observedAt,
		ThicknessMM:  thick,
		TemperatureC: -4, WindMS: 6, HumidityPct: 90,
	}
}

// TestIcingTrendLateObservationBug 复现“迟到观测污染趋势窗口”的缺陷。
//
// 场景：某区段先有一条较高旧观测，随后连续三次观测稳定增长，
// 之后又补录了一条观测时间更早的迟到数据。趋势查询本应判定
// 有效的最近三次增长为“增长”，却错误判定为“未增长”。
//
// 根因（修复前）：
//  - RecentBySection 按 id（插入顺序）而非业务观测时间排序，
//    迟到观测因晚插入获得最大 id，被错误纳入“最近”窗口并挤占真实最新样本；
//  - 末尾 obs[:len-1] 截断又无差别丢弃一个样本，进一步压缩有效样本数；
//  - IsGrowingTrend 在全量切片上判断，未只取最近 count 条，任一非递增项都会否决。
func TestIcingTrendLateObservationBug(t *testing.T) {
	ctx := context.Background()
	s := newStack(t)
	f := s.setupFixture(t)

	// 时间轴（业务观测时间，单位：小时，自 testBase 起）
	//  t=0h  旧观测：厚度 15（较高，作为历史基线）
	//  t=1h  16
	//  t=2h  17
	//  t=3h  18   ← 最近三次稳定增长：16→17→18，应判定为增长
	//  迟到观测：观测时间 t=0.5h，厚度 20（更早、更高），补录时插入，id 最大
	s.Clk.Set(testBase)
	mustRecord(t, s, f, testBase.Add(0*time.Hour), 15) // id=1 旧基线
	mustRecord(t, s, f, testBase.Add(1*time.Hour), 16) // id=2 增长①
	mustRecord(t, s, f, testBase.Add(2*time.Hour), 17) // id=3 增长②
	mustRecord(t, s, f, testBase.Add(3*time.Hour), 18) // id=4 增长③（最新）
	// 补录一条观测时间更早的迟到数据（观测时间 t=0.5h，厚度 20，更高）
	mustRecord(t, s, f, testBase.Add(30*time.Minute), 20) // id=5 迟到，id 最大

	// 以不同窗口大小查询：趋势应只看业务观测时间最近的样本。
	// 修复后：窗口按 observed_at 取最近 N 条，迟到观测因观测时间早被排除在
	//  最近窗口之外，最近三次 16→17→18 严格递增 → Growing=true。
	// 不论窗口多大，增速与判定都只基于最近 3 条样本，因此各 limit 结果一致。
	limits := []int{0 /*默认10*/, 3, 5, 10, 50}
	var (
		wantRate float64
		wantSeq  string
	)
	for i, limit := range limits {
		res, err := s.Queries.IcingTrend(ctx, f.Section1, limit)
		if err != nil {
			t.Fatalf("limit=%d: IcingTrend 查询失败: %v", limit, err)
		}
		if !res.Growing {
			t.Fatalf("limit=%d: 最近三次稳定增长应判定为增长，实际 growing=false；观测序列=%v",
				limit, thicknessSeq(res.Observations))
		}
		// 修复后返回顺序须按业务观测时间严格升序，最新样本排在末尾。
		if err := assertObservedAtAsc(res.Observations); err != nil {
			t.Fatalf("limit=%d: 观测顺序非按观测时间升序: %v", limit, err)
		}
		// 窗口内最新样本须为业务观测时间最晚的一条（厚度 18@t=3h），
		// 不得是 id 最大、观测时间更早的迟到观测（20@t=0.5h）。
		if last := res.Observations[len(res.Observations)-1]; last.ThicknessMM != 18 {
			t.Fatalf("limit=%d: 最新样本应为厚度 18（t=3h），实际 %v", limit, last.ThicknessMM)
		}
		// 增速须基于业务观测时间最近样本区间计算，且与窗口大小无关。
		if res.GrowthRateMMPerH <= 0 {
			t.Fatalf("limit=%d: 增长趋势的增速应为正，实际 %v", limit, res.GrowthRateMMPerH)
		}
		if i == 0 {
			wantRate = res.GrowthRateMMPerH
			wantSeq = thicknessSeqTail(res.Observations, 3)
		} else {
			if res.GrowthRateMMPerH != wantRate {
				t.Fatalf("limit=%d: 增速应与基准一致 %v，实际 %v", limit, wantRate, res.GrowthRateMMPerH)
			}
			if got := thicknessSeqTail(res.Observations, 3); got != wantSeq {
				t.Fatalf("limit=%d: 最近三条样本序列应与基准一致 %v，实际 %v", limit, wantSeq, got)
			}
		}
	}
	// 最近三条 16→17→18（t=1h→3h），增速 = (18-16)/2h = 1.0 mm/h。
	if wantRate != 1.0 {
		t.Fatalf("增速期望 1.0 mm/h，实际 %v", wantRate)
	}
}

// mustRecord 记录一条观测，失败即终止。
func mustRecord(t *testing.T, s *stack, f fixture, observedAt time.Time, thick float64) {
	t.Helper()
	if _, err := s.Observations.Record(context.Background(),
		mkObs(f.StationID, f.Section1, observedAt, thick), "tester"); err != nil {
		t.Fatalf("记录观测失败(t=%v,厚=%v): %v", observedAt, thick, err)
	}
}

// thicknessSeq 提取厚度序列，便于失败信息可读。
func thicknessSeq(obs []domain.Observation) []float64 {
	out := make([]float64, len(obs))
	for i, o := range obs {
		out[i] = o.ThicknessMM
	}
	return out
}

// thicknessSeqTail 返回末尾 n 条厚度的扁平字符串，用于跨窗口一致性断言。
func thicknessSeqTail(obs []domain.Observation, n int) string {
	if len(obs) > n {
		obs = obs[len(obs)-n:]
	}
	out := make([]float64, len(obs))
	for i, o := range obs {
		out[i] = o.ThicknessMM
	}
	return fmt.Sprintf("%v", out)
}

// assertObservedAtAsc 断言切片按 ObservedAt 严格升序。
func assertObservedAtAsc(obs []domain.Observation) error {
	for i := 1; i < len(obs); i++ {
		if !obs[i].ObservedAt.After(obs[i-1].ObservedAt) {
			return fmt.Errorf("位置 %d: %v 不在 %v 之后", i, obs[i].ObservedAt, obs[i-1].ObservedAt)
		}
	}
	return nil
}

// TestHTTPIcingTrendLateObservation HTTP 层验证趋势接口：
// 返回字段与顺序契约（growing / growth_rate_mm_per_h / observations 按观测时间升序）。
func TestHTTPIcingTrendLateObservation(t *testing.T) {
	s := newStack(t)
	f := s.setupFixture(t)
	ts := s.newHTTP(t)
	base := ts.URL + "/api/v1"
	post := func(body any) (int, map[string]any) {
		code, resp, _ := httpDo(t, "POST", base+"/observations", body, nil)
		return code, resp
	}
	rec := func(at time.Time, thick float64) {
		code, resp := post(map[string]any{
			"station_id": f.StationID, "section_id": f.Section1,
			"observed_at": at.Format(time.RFC3339),
			"thickness_mm": thick, "temperature_c": -4, "wind_ms": 6, "humidity_pct": 90,
		})
		if code != 201 {
			t.Fatalf("上报观测失败: %d %v", code, resp)
		}
	}
	rec(testBase.Add(0*time.Hour), 15) // 旧基线
	rec(testBase.Add(1*time.Hour), 16) // 增长①
	rec(testBase.Add(2*time.Hour), 17) // 增长②
	rec(testBase.Add(3*time.Hour), 18) // 增长③（最新）
	rec(testBase.Add(30*time.Minute), 20) // 迟到补录（观测时间更早、更高）

	code, resp, _ := httpDo(t, "GET",
		base+"/queries/icing-trend?section_id="+itoa(f.Section1)+"&limit=10", nil, nil)
	if code != 200 {
		t.Fatalf("趋势查询失败: %d %v", code, resp)
	}
	if got, _ := resp["growing"].(bool); !got {
		t.Fatalf("HTTP 趋势应判定为增长，实际 growing=%v", resp["growing"])
	}
	if rate, _ := resp["growth_rate_mm_per_h"].(float64); rate <= 0 {
		t.Fatalf("HTTP 增速应为正，实际 %v", resp["growth_rate_mm_per_h"])
	}
	// 返回观测须按观测时间升序，末尾为最新样本 18（不含迟到的 20）。
	arr, _ := resp["observations"].([]any)
	if len(arr) < 3 {
		t.Fatalf("HTTP 观测样本过少: %d", len(arr))
	}
	last, _ := arr[len(arr)-1].(map[string]any)
	if last["thickness_mm"].(float64) != 18 {
		t.Fatalf("HTTP 最新样本应为 18，实际 %v", last["thickness_mm"])
	}
}

// itoa 简单 int64 转字符串（避免引入 strconv 到本测试文件的额外依赖）。
func itoa(v int64) string {
	return fmt.Sprintf("%d", v)
}
