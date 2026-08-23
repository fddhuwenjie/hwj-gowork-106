package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
	"icesvc/internal/service"
)

// RetryProcessor 失败作业重试处理器：作业记录落库，进程重启后继续重试。
type RetryProcessor struct {
	r           repository.Repos
	clk         clock.Clock
	log         *slog.Logger
	batches     *service.BatchService
	baseBackoff time.Duration
}

// NewRetryProcessor 创建重试处理器。
func NewRetryProcessor(r repository.Repos, clk clock.Clock, log *slog.Logger, batches *service.BatchService) *RetryProcessor {
	return &RetryProcessor{r: r, clk: clk, log: log, batches: batches, baseBackoff: 30 * time.Second}
}

// NewRetryJob 周期性重试作业入口。
func (p *RetryProcessor) NewRetryJob() func(ctx context.Context) error {
	return p.RunOnce
}

// RunOnce 执行一轮到点作业（pending/failed 且到点）。
func (p *RetryProcessor) RunOnce(ctx context.Context) error {
	runs, err := p.r.Jobs.DueRuns(ctx, p.clk.Now(), 20)
	if err != nil {
		return err
	}
	for _, run := range runs {
		if err := p.execute(ctx, &run); err != nil {
			p.log.Error("作业执行失败", "job_run_id", run.ID, "kind", run.Kind, "error", err)
		}
	}
	return nil
}

func (p *RetryProcessor) execute(ctx context.Context, run *domain.JobRun) error {
	if err := p.r.Jobs.MarkRunning(ctx, run.ID); err != nil {
		return err
	}
	err := p.handle(ctx, run)
	now := p.clk.Now()
	if err == nil {
		p.log.Info("作业执行成功", "job_run_id", run.ID, "kind", run.Kind)
		return p.r.Jobs.MarkDone(ctx, run.ID, now)
	}
	attempts := run.Attempts + 1
	if attempts >= run.MaxAttempts {
		return p.r.Jobs.MarkDead(ctx, run.ID, err.Error(), now)
	}
	next := now.Add(p.backoff(attempts))
	return p.r.Jobs.MarkFailed(ctx, run.ID, attempts, next, err.Error(), now)
}

// backoff 指数退避：30s、60s、120s……
func (p *RetryProcessor) backoff(attempts int) time.Duration {
	d := p.baseBackoff
	for i := 1; i < attempts; i++ {
		d *= 2
	}
	return d
}

func (p *RetryProcessor) handle(ctx context.Context, run *domain.JobRun) error {
	switch run.Kind {
	case domain.JobKindUpcomingReminder:
		var payload struct {
			TicketID int64 `json:"ticket_id"`
		}
		if err := json.Unmarshal([]byte(run.Payload), &payload); err != nil {
			return err
		}
		return p.checkUpcoming(ctx, payload.TicketID)
	case domain.JobKindBatchRecheck:
		var payload struct {
			BatchID int64 `json:"batch_id"`
		}
		if err := json.Unmarshal([]byte(run.Payload), &payload); err != nil {
			return err
		}
		return p.batches.RecheckFailed(ctx, payload.BatchID)
	default:
		return fmt.Errorf("未知作业类型 %s", run.Kind)
	}
}

// checkUpcoming 临期提醒：措施齐备则完成，否则失败等待重试。
func (p *RetryProcessor) checkUpcoming(ctx context.Context, ticketID int64) error {
	t, err := p.r.Tickets.Get(ctx, ticketID)
	if err != nil {
		return err
	}
	if t.Status != domain.TicketApproved {
		return nil // 已推进或撤销，无需再提醒
	}
	sections, err := p.r.Circuits.SectionsOfCircuit(ctx, t.CircuitID)
	if err != nil {
		return err
	}
	measures, err := p.r.Measures.ListByTicket(ctx, ticketID)
	if err != nil {
		return err
	}
	return domain.CheckMeasuresComplete(sections, measures, t.WindowStart, t.WindowEnd)
}
