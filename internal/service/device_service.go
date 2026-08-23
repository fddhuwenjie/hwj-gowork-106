package service

import (
	"context"

	"icesvc/internal/audit"
	"icesvc/internal/clock"
	"icesvc/internal/domain"
	"icesvc/internal/repository"
)

// DeviceService 融冰设备服务。
type DeviceService struct {
	r   repository.Repos
	clk clock.Clock
}

// NewDeviceService 创建设备服务。
func NewDeviceService(r repository.Repos, clk clock.Clock) *DeviceService {
	return &DeviceService{r: r, clk: clk}
}

// Create 设备建档。
func (s *DeviceService) Create(ctx context.Context, d *domain.Device, actor string) (*domain.Device, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	now := s.clk.Now()
	d.Status = domain.StatusActive
	d.CreatedAt, d.UpdatedAt = now, now
	if err := s.r.Devices.Create(ctx, d); err != nil {
		return nil, err
	}
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "device", EntityID: d.ID, Action: domain.AuditCreate,
		Actor: actor, Detail: d, CreatedAt: now,
	})
	return d, nil
}

// List 分页查询设备。
func (s *DeviceService) List(ctx context.Context, cursor, limit int64) ([]domain.Device, error) {
	return s.r.Devices.List(ctx, cursor, limit)
}

// SetStatus 设备启用/停用（停用保留审计）。
func (s *DeviceService) SetStatus(ctx context.Context, id, version int64, target, actor string) (*domain.Device, error) {
	d, err := s.r.Devices.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if d.Status == target {
		return nil, domain.StateIllegal("device", d.Status, target)
	}
	if err := s.r.Devices.SetStatus(ctx, id, version, target, s.clk.Now()); err != nil {
		return nil, err
	}
	_ = audit.Record(ctx, s.r.Tx.Execer(ctx), audit.Entry{
		EntityType: "device", EntityID: id, Action: domain.AuditDisable,
		Actor: actor, Detail: map[string]any{"target": target}, CreatedAt: s.clk.Now(),
	})
	return s.r.Devices.Get(ctx, id)
}
