package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/httpx"
	"icesvc/internal/repository"
	"icesvc/internal/service"
)

// Deps HTTP 服务装配依赖。
type Deps struct {
	Log          *slog.Logger
	Clock        clock.Clock
	Repos        repository.Repos
	Ping         func(ctx context.Context) error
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
	// JobMaxAttempts 后台作业最大重试次数（批次失败入队时使用）。
	JobMaxAttempts int
}

// Server HTTP 服务。
type Server struct {
	d      Deps
	router *httpx.Router
	idem   httpx.IdemStore
	mux    *http.ServeMux
}

// NewServer 创建并注册全部路由。
func NewServer(d Deps) *Server {
	s := &Server{
		d:      d,
		router: httpx.NewRouter(),
		idem:   idemStoreAdapter{repo: d.Repos.Idem},
		mux:    http.NewServeMux(),
	}
	s.registerAPI()
	s.registerUI()
	return s
}

// Handler 返回根处理器（含中间件）。
func (s *Server) Handler() http.Handler {
	return httpx.WithRecover(s.d.Log, httpx.WithLogging(s.d.Log, s.mux))
}

func (s *Server) registerAPI() {
	rt := s.router

	// 线路与拓扑
	rt.Handle("POST", "/api/v1/lines", s.createLine)
	rt.Handle("GET", "/api/v1/lines", s.listLines)
	rt.Handle("GET", "/api/v1/lines/{id}", s.getLine)
	rt.Handle("POST", "/api/v1/lines/{id}/disable", s.disableLine)
	rt.Handle("POST", "/api/v1/lines/{id}/enable", s.enableLine)
	rt.Handle("POST", "/api/v1/lines/{id}/sections", s.createSection)
	rt.Handle("GET", "/api/v1/lines/{id}/sections", s.listSections)
	rt.Handle("POST", "/api/v1/sections/{id}/disable", s.disableSection)
	rt.Handle("POST", "/api/v1/sections/{id}/enable", s.enableSection)
	rt.Handle("POST", "/api/v1/lines/{id}/circuits", s.createCircuit)
	rt.Handle("GET", "/api/v1/lines/{id}/circuits", s.listCircuits)

	// 气象站与观测
	rt.Handle("POST", "/api/v1/stations", s.createStation)
	rt.Handle("GET", "/api/v1/stations", s.listStations)
	rt.Handle("POST", "/api/v1/observations", s.createObservation)
	rt.Handle("GET", "/api/v1/observations", s.listObservations)

	// 规则与预警
	rt.Handle("POST", "/api/v1/rules", s.createRule)
	rt.Handle("GET", "/api/v1/rules", s.listRules)
	rt.Handle("POST", "/api/v1/rules/{id}/enable", s.enableRule)
	rt.Handle("GET", "/api/v1/warnings", s.listWarnings)
	rt.Handle("POST", "/api/v1/warnings/{id}/ack", s.ackWarning)
	rt.Handle("POST", "/api/v1/warnings/{id}/close", s.closeWarning)

	// 设备
	rt.Handle("POST", "/api/v1/devices", s.createDevice)
	rt.Handle("GET", "/api/v1/devices", s.listDevices)
	rt.Handle("POST", "/api/v1/devices/{id}/disable", s.disableDevice)
	rt.Handle("POST", "/api/v1/devices/{id}/enable", s.enableDevice)

	// 作业票与措施
	rt.Handle("POST", "/api/v1/tickets", httpx.Idempotent(s.idem, "tickets", s.createTicket))
	rt.Handle("GET", "/api/v1/tickets", s.listTickets)
	rt.Handle("GET", "/api/v1/tickets/{id}", s.getTicket)
	rt.Handle("POST", "/api/v1/tickets/{id}/submit", s.submitTicket)
	rt.Handle("POST", "/api/v1/tickets/{id}/approve", s.approveTicket)
	rt.Handle("POST", "/api/v1/tickets/{id}/cancel", s.cancelTicket)
	rt.Handle("POST", "/api/v1/tickets/{id}/measures", s.createMeasure)
	rt.Handle("GET", "/api/v1/tickets/{id}/measures", s.listMeasures)
	rt.Handle("POST", "/api/v1/measures/{id}/confirm", s.confirmMeasure)

	// 融冰批次与巡检
	rt.Handle("POST", "/api/v1/tickets/{id}/activate", s.activateTicket)
	rt.Handle("POST", "/api/v1/tickets/{id}/seal", httpx.Idempotent(s.idem, "seal", s.sealBatch))
	rt.Handle("GET", "/api/v1/batches", s.listBatches)
	rt.Handle("GET", "/api/v1/batches/{id}", s.getBatch)
	rt.Handle("POST", "/api/v1/batches/{id}/readings", s.addReading)
	rt.Handle("GET", "/api/v1/batches/{id}/readings", s.listReadings)
	rt.Handle("POST", "/api/v1/batches/{id}/seal", s.finishBatch)
	rt.Handle("POST", "/api/v1/batches/{id}/fail", s.failBatch)

	// 复电与许可
	rt.Handle("POST", "/api/v1/batches/{id}/restorations", httpx.Idempotent(s.idem, "restorations", s.applyRestoration))
	rt.Handle("GET", "/api/v1/restorations", s.listRestorations)
	rt.Handle("POST", "/api/v1/restorations/{id}/review", s.reviewRestoration)
	rt.Handle("GET", "/api/v1/permits", s.listPermits)
	rt.Handle("POST", "/api/v1/permits/{id}/revoke", s.revokePermit)

	// 业务查询
	rt.Handle("GET", "/api/v1/queries/unfinished-sections", s.unfinishedSections)
	rt.Handle("GET", "/api/v1/queries/device-conflicts", s.deviceConflicts)
	rt.Handle("GET", "/api/v1/queries/icing-trend", s.icingTrend)
	rt.Handle("GET", "/api/v1/queries/expiring-measures", s.expiringMeasures)
	rt.Handle("GET", "/api/v1/queries/restoration-gaps", s.restorationGaps)

	// 后台作业记录
	rt.Handle("GET", "/api/v1/jobs", s.listJobs)

	s.mux.Handle("/api/", s.router)
	s.mux.Handle("/healthz", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			httpx.WriteError(w, domain.New(domain.CodeValidation, "方法不允许"))
			return
		}
		if err := s.healthz(w, r); err != nil {
			httpx.WriteError(w, err)
		}
	}))
}

// healthz 健康检查（含 DB 探活）。
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) error {
	if s.d.Ping != nil {
		if err := s.d.Ping(r.Context()); err != nil {
			return domain.New(domain.CodeInternal, "数据库不可用")
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   s.d.Clock.Now(),
	})
	return nil
}
