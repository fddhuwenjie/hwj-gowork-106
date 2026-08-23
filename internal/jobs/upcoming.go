package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// NewUpcomingJob 临期作业扫描：窗口即将开始但措施未齐备的票，入队提醒作业（去重幂等）。
func NewUpcomingJob(r repository.Repos, clk clock.Clock, leadHours, maxAttempts int, log *slog.Logger) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		before := clk.Now().Add(time.Duration(leadHours) * time.Hour)
		tickets, err := r.Tickets.ListUpcoming(ctx, domain.TicketApproved, before)
		if err != nil {
			return err
		}
		for _, t := range tickets {
			sections, err := r.Circuits.SectionsOfCircuit(ctx, t.CircuitID)
			if err != nil {
				return err
			}
			measures, err := r.Measures.ListByTicket(ctx, t.ID)
			if err != nil {
				return err
			}
			if domain.CheckMeasuresComplete(sections, measures, t.WindowStart, t.WindowEnd) == nil {
				continue // 措施齐备，无需提醒
			}
			run := &domain.JobRun{
				JobName: "upcoming-reminder", Kind: domain.JobKindUpcomingReminder,
				Payload:     fmt.Sprintf(`{"ticket_id":%d}`, t.ID),
				Status:      domain.JobPending,
				MaxAttempts: maxAttempts,
				NextRetryAt: clk.Now(),
				DedupeKey:   fmt.Sprintf("upcoming-%d", t.ID),
				CreatedAt:   clk.Now(), UpdatedAt: clk.Now(),
			}
			if err := r.Jobs.Enqueue(ctx, run); err != nil {
				if de, ok := err.(*domain.Error); ok && de.Code == domain.CodeConflict {
					continue // 已入队：幂等跳过
				}
				return err
			}
			log.Info("临期作业提醒已入队", "ticket_id", t.ID, "ticket_no", t.TicketNo)
		}
		return nil
	}
}
