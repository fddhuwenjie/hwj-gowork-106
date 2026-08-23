package sqlite

import (
	"context"
	"database/sql"
	"time"

	"icesvc/internal/domain"
)

// DeviceRepo 融冰设备 SQLite 仓储。
type DeviceRepo struct{ st *Store }

// NewDeviceRepo 创建设备仓储。
func NewDeviceRepo(st *Store) *DeviceRepo { return &DeviceRepo{st} }

// Create 设备建档。
func (r *DeviceRepo) Create(ctx context.Context, d *domain.Device) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO devices(code, name, device_type, voltage_level, max_length_km, max_sections, status, version, created_at, updated_at)
		 VALUES(?,?,?,?,?,?,?,1,?,?)`,
		d.Code, d.Name, d.DeviceType, d.VoltageLevel, d.MaxLengthKM, d.MaxSections,
		d.Status, fmtTime(d.CreatedAt), fmtTime(d.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "融冰设备", "编码")
	}
	d.ID, _ = res.LastInsertId()
	d.Version = 1
	return nil
}

// Get 按 ID 读取设备。
func (r *DeviceRepo) Get(ctx context.Context, id int64) (*domain.Device, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, deviceSelect+` WHERE id=?`, id)
	d, err := scanDevice(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("融冰设备", id)
	}
	return d, err
}

// List 稳定分页。
func (r *DeviceRepo) List(ctx context.Context, cursor, limit int64) ([]domain.Device, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		deviceSelect+` WHERE id > ? ORDER BY id LIMIT ?`, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// SetStatus 乐观锁状态更新。
func (r *DeviceRepo) SetStatus(ctx context.Context, id, version int64, status string, now time.Time) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE devices SET status=?, version=version+1, updated_at=? WHERE id=? AND version=?`,
		status, fmtTime(now), id, version)
	if err != nil {
		return err
	}
	return checkAffected(ctx, r.st.dbtx(ctx), res, "devices", "融冰设备", id)
}

const deviceSelect = `SELECT id, code, name, device_type, voltage_level, max_length_km, max_sections,
	status, version, created_at, updated_at FROM devices`

func scanDevice(row rowScanner) (*domain.Device, error) {
	var d domain.Device
	var created, updated string
	err := row.Scan(&d.ID, &d.Code, &d.Name, &d.DeviceType, &d.VoltageLevel,
		&d.MaxLengthKM, &d.MaxSections, &d.Status, &d.Version, &created, &updated)
	if err != nil {
		return nil, err
	}
	d.CreatedAt = parseTime(created)
	d.UpdatedAt = parseTime(updated)
	return &d, nil
}
