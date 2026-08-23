// Package jobs 后台作业：预警扫描、临期作业、许可到期、失败作业重试，均可重启恢复。
package jobs

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Job 周期性后台作业。
type Job struct {
	Name     string
	Interval time.Duration
	Run      func(ctx context.Context) error
}

// Scheduler 后台作业调度器。
type Scheduler struct {
	log  *slog.Logger
	jobs []Job
	wg   sync.WaitGroup
}

// NewScheduler 创建调度器。
func NewScheduler(log *slog.Logger, jobs ...Job) *Scheduler {
	return &Scheduler{log: log, jobs: jobs}
}

// Start 启动全部作业（每个作业独立 goroutine + ticker）。
func (s *Scheduler) Start(ctx context.Context) {
	for _, j := range s.jobs {
		j := j
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.runOnce(ctx, j)
			ticker := time.NewTicker(j.Interval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					s.runOnce(ctx, j)
				}
			}
		}()
	}
	s.log.Info("后台作业调度器已启动", "jobs", len(s.jobs))
}

// Stop 等待全部作业退出。
func (s *Scheduler) Stop() { s.wg.Wait() }

func (s *Scheduler) runOnce(ctx context.Context, j Job) {
	defer func() {
		if p := recover(); p != nil {
			s.log.Error("后台作业 panic", "job", j.Name, "panic", p)
		}
	}()
	if err := j.Run(ctx); err != nil {
		s.log.Error("后台作业失败", "job", j.Name, "error", err)
		return
	}
	s.log.Debug("后台作业完成", "job", j.Name)
}
