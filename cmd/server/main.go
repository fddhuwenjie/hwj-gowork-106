// Command server 高压输电线路覆冰监测、融冰调度与复电放行服务入口。
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"icesvc/internal/clock"
	"icesvc/internal/config"
	"icesvc/internal/httpapi"
	"icesvc/internal/jobs"
	"icesvc/internal/logging"
	"icesvc/internal/repository/sqlite"
	"icesvc/internal/service"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "启动失败:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(cfg.LogLevel, os.Stdout)
	clk := clock.Real{}

	store, err := sqlite.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer store.Close()

	if err := sqlite.Migrate(context.Background(), store.DB()); err != nil {
		return fmt.Errorf("迁移失败: %w", err)
	}
	log.Info("数据库已就绪", "db_path", cfg.DBPath)

	repos := sqlite.NewRepos(store)

	// 服务装配
	lines := service.NewLineService(repos, clk)
	topology := service.NewTopologyService(repos, clk)
	stations := service.NewStationService(repos, clk)
	rules := service.NewRuleService(repos, clk)
	observations := service.NewObservationService(repos, clk)
	warnings := service.NewWarningService(repos, clk)
	devices := service.NewDeviceService(repos, clk)
	tickets := service.NewTicketService(repos, clk)
	measures := service.NewMeasureService(repos, clk)
	batches := service.NewBatchService(repos, clk)
	restorations := service.NewRestorationService(repos, clk, time.Duration(cfg.PermitTTLHours)*time.Hour)
	permits := service.NewPermitService(repos, clk)
	queries := service.NewQueryService(repos, clk)

	// 后台作业（状态落库，可重启恢复）
	retry := jobs.NewRetryProcessor(repos, clk, log, batches)
	scheduler := jobs.NewScheduler(log,
		jobs.Job{Name: "warning-scan", Interval: cfg.WarningScanInterval, Run: jobs.NewWarningScanJob(warnings, log)},
		jobs.Job{Name: "upcoming-scan", Interval: cfg.UpcomingScanInterval, Run: jobs.NewUpcomingJob(repos, clk, cfg.UpcomingLeadHours, cfg.JobMaxAttempts, log)},
		jobs.Job{Name: "permit-expire", Interval: cfg.PermitExpireInterval, Run: jobs.NewPermitExpireJob(permits, log)},
		jobs.Job{Name: "job-retry", Interval: cfg.RetryInterval, Run: retry.NewRetryJob()},
	)

	server := httpapi.NewServer(httpapi.Deps{
		Log:            log,
		Clock:          clk,
		Repos:          repos,
		Ping:           store.Ping,
		Lines:          lines,
		Topology:       topology,
		Stations:       stations,
		Rules:          rules,
		Observations:   observations,
		Warnings:       warnings,
		Devices:        devices,
		Tickets:        tickets,
		Measures:       measures,
		Batches:        batches,
		Restorations:   restorations,
		Permits:        permits,
		Queries:        queries,
		JobMaxAttempts: cfg.JobMaxAttempts,
	})

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	scheduler.Start(ctx)
	defer scheduler.Stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("HTTP 服务已启动", "port", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		log.Info("收到退出信号，开始优雅关闭")
	case err := <-errCh:
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("优雅关闭失败: %w", err)
	}
	log.Info("服务已停止")
	return nil
}
