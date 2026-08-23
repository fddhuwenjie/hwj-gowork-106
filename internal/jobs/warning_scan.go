package jobs

import (
	"context"
	"log/slog"

	"icesvc/internal/service"
)

// NewWarningScanJob 预警扫描作业：游标落库，重启后从上次位置续扫。
func NewWarningScanJob(ws *service.WarningService, log *slog.Logger) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		created, err := ws.ScanOnce(ctx)
		if err != nil {
			return err
		}
		if created > 0 {
			log.Info("预警扫描生成新预警", "count", created)
		}
		return nil
	}
}
