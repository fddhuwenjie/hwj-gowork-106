package jobs

import (
	"context"
	"log/slog"

	"icesvc/internal/service"
)

// NewPermitExpireJob 许可到期作业：到期许可置 expired 并写审计。
func NewPermitExpireJob(ps *service.PermitService, log *slog.Logger) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		n, err := ps.ExpireDue(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			log.Info("许可到期处理完成", "count", n)
		}
		return nil
	}
}
