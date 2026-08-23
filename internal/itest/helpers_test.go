// Package itest 集成测试：真实临时 SQLite 文件 + 完整服务装配。
package itest

import (
	"context"
	"io"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/httpapi"
	"icesvc/internal/logging"
	"icesvc/internal/repository"
	"icesvc/internal/repository/sqlite"
	"icesvc/internal/service"
)

// testBase 测试起点时间（固定，便于边界断言）。
var testBase = time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC)

// stack 完整服务装配。
type stack struct {
	Store        *sqlite.Store
	Clk          *clock.Fake
	Repos        repository.Repos
	Lines        *service.LineService
	Topology     *service.TopologyService
	Stations     *service.StationService
	Rules        *service.RuleService
	Observations *service.ObservationService
	Warnings     *service.WarningService
	Devices      *service.DeviceService
	Tickets      *service.TicketService
	Measures     *service.MeasureService
	Batches      *service.BatchService
	Restorations *service.RestorationService
	Permits      *service.PermitService
	Queries      *service.QueryService
}

// newStackOnPath 在指定 SQLite 文件上装配服务（重启恢复测试复用同一路径）。
func newStackOnPath(t *testing.T, dbPath string, clk *clock.Fake) *stack {
	t.Helper()
	store, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	if err := sqlite.Migrate(context.Background(), store.DB()); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	repos := sqlite.NewRepos(store)
	return &stack{
		Store:        store,
		Clk:          clk,
		Repos:        repos,
		Lines:        service.NewLineService(repos, clk),
		Topology:     service.NewTopologyService(repos, clk),
		Stations:     service.NewStationService(repos, clk),
		Rules:        service.NewRuleService(repos, clk),
		Observations: service.NewObservationService(repos, clk),
		Warnings:     service.NewWarningService(repos, clk),
		Devices:      service.NewDeviceService(repos, clk),
		Tickets:      service.NewTicketService(repos, clk),
		Measures:     service.NewMeasureService(repos, clk),
		Batches:      service.NewBatchService(repos, clk),
		Restorations: service.NewRestorationService(repos, clk, 24*time.Hour),
		Permits:      service.NewPermitService(repos, clk),
		Queries:      service.NewQueryService(repos, clk),
	}
}

// newStack 在临时目录新建 SQLite 文件并装配服务。
func newStack(t *testing.T) *stack {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	return newStackOnPath(t, dbPath, clock.NewFake(testBase))
}

// newHTTP 基于服务装配启动 httptest 服务器。
func (s *stack) newHTTP(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httpapi.NewServer(httpapi.Deps{
		Log:            logging.New("error", io.Discard),
		Clock:          s.Clk,
		Repos:          s.Repos,
		Ping:           s.Store.Ping,
		Lines:          s.Lines,
		Topology:       s.Topology,
		Stations:       s.Stations,
		Rules:          s.Rules,
		Observations:   s.Observations,
		Warnings:       s.Warnings,
		Devices:        s.Devices,
		Tickets:        s.Tickets,
		Measures:       s.Measures,
		Batches:        s.Batches,
		Restorations:   s.Restorations,
		Permits:        s.Permits,
		Queries:        s.Queries,
		JobMaxAttempts: 3,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

// fixture 常用基础数据：线路 + 2 区段 + 回路 + 气象站 + 启用规则 + 设备。
type fixture struct {
	LineID    int64
	Section1  int64
	Section2  int64
	CircuitID int64
	StationID int64
	RuleID    int64
	DeviceID  int64
}

// setupFixture 创建基础数据并启用规则。
func (s *stack) setupFixture(t *testing.T) fixture {
	t.Helper()
	ctx := context.Background()
	var f fixture

	line, err := s.Lines.Create(ctx, &domain.Line{
		Code: "L500-A", Name: "500kV甲线", VoltageLevel: "500kV", Region: "华北",
	}, "tester")
	if err != nil {
		t.Fatalf("建档线路失败: %v", err)
	}
	f.LineID = line.ID

	sec1, err := s.Topology.AddSection(ctx, line.ID, &domain.Section{
		Code: "S01", SeqNo: 1, StartTower: "T001", EndTower: "T020", LengthKM: 8.5,
	}, "tester")
	if err != nil {
		t.Fatalf("建档区段1失败: %v", err)
	}
	f.Section1 = sec1.ID
	sec2, err := s.Topology.AddSection(ctx, line.ID, &domain.Section{
		Code: "S02", SeqNo: 2, StartTower: "T020", EndTower: "T041", LengthKM: 9.0,
	}, "tester")
	if err != nil {
		t.Fatalf("建档区段2失败: %v", err)
	}
	f.Section2 = sec2.ID

	circuit, err := s.Topology.CreateCircuit(ctx, line.ID, &domain.Circuit{
		Code: "C1", Name: "一回", SectionIDs: []int64{sec1.ID, sec2.ID},
	}, "tester")
	if err != nil {
		t.Fatalf("建档回路失败: %v", err)
	}
	f.CircuitID = circuit.ID

	st, err := s.Stations.Create(ctx, &domain.Station{
		Code: "WS01", Name: "一号气象站", LineID: line.ID, SectionID: sec1.ID,
	}, "tester")
	if err != nil {
		t.Fatalf("建档气象站失败: %v", err)
	}
	f.StationID = st.ID

	rule, err := s.Rules.Create(ctx, &domain.RuleVersion{
		VersionNo: "v1", WarnThicknessMM: 10, AlarmThicknessMM: 20,
		GrowthRateMMPerH: 2, MaxWindMS: 15, SafeThicknessMM: 5, CreatedBy: "tester",
	}, "tester")
	if err != nil {
		t.Fatalf("建档规则失败: %v", err)
	}
	if _, err := s.Rules.Enable(ctx, rule.ID, "tester"); err != nil {
		t.Fatalf("启用规则失败: %v", err)
	}
	f.RuleID = rule.ID

	dev, err := s.Devices.Create(ctx, &domain.Device{
		Code: "DC-01", Name: "直流融冰装置", DeviceType: "dc",
		VoltageLevel: "500kV", MaxLengthKM: 30, MaxSections: 5,
	}, "tester")
	if err != nil {
		t.Fatalf("建档设备失败: %v", err)
	}
	f.DeviceID = dev.ID
	return f
}
