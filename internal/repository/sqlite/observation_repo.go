package sqlite

import (
	"context"
	"database/sql"

	"icesvc/internal/domain"
)

// ObservationRepo 覆冰观测 SQLite 仓储（只增不改）。
type ObservationRepo struct{ st *Store }

// NewObservationRepo 创建观测仓储。
func NewObservationRepo(st *Store) *ObservationRepo { return &ObservationRepo{st} }

// Create 追加观测。
func (r *ObservationRepo) Create(ctx context.Context, o *domain.Observation) error {
	var batchID any
	if o.BatchID != nil {
		batchID = *o.BatchID
	}
	late := 0
	if o.Late {
		late = 1
	}
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO observations(station_id, section_id, observed_at, thickness_mm,
		   temperature_c, wind_ms, humidity_pct, level, late, batch_id, created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		o.StationID, o.SectionID, fmtTime(o.ObservedAt), o.ThicknessMM, o.TemperatureC,
		o.WindMS, o.HumidityPct, o.Level, late, batchID, fmtTime(o.CreatedAt))
	if err != nil {
		return mapSQLError(err, "覆冰观测", "关联")
	}
	o.ID, _ = res.LastInsertId()
	return nil
}

// ListBySection 按区段稳定分页（按主键升序）。
func (r *ObservationRepo) ListBySection(ctx context.Context, sectionID, cursor, limit int64) ([]domain.Observation, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		observationListSelect+` WHERE section_id=? AND id > ? ORDER BY id LIMIT ?`, sectionID, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanObservations(rows)
}

// RecentBySection 读取区段最近 N 条观测（按观测时间升序返回）。
func (r *ObservationRepo) RecentBySection(ctx context.Context, sectionID int64, limit int) ([]domain.Observation, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		obsSelect+` WHERE section_id=? ORDER BY observed_at DESC, id DESC LIMIT ?`, sectionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	obs, err := scanObservations(rows)
	if err != nil {
		return nil, err
	}
	// 反转为时间升序，便于趋势判断。
	for i, j := 0, len(obs)-1; i < j; i, j = i+1, j-1 {
		obs[i], obs[j] = obs[j], obs[i]
	}
	return obs, nil
}

// LatestBySection 读取区段最新一条观测。
func (r *ObservationRepo) LatestBySection(ctx context.Context, sectionID int64) (*domain.Observation, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx,
		obsSelect+` WHERE section_id=? ORDER BY observed_at DESC, id DESC LIMIT 1`, sectionID)
	o, err := scanObservation(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return o, err
}

// ListAfterID 预警扫描增量读取。
func (r *ObservationRepo) ListAfterID(ctx context.Context, afterID, limit int64) ([]domain.Observation, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		obsSelect+` WHERE id > ? ORDER BY id LIMIT ?`, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanObservations(rows)
}

const observationListSelect = `SELECT id, station_id, section_id, observed_at, thickness_mm,
	temperature_c, wind_ms, humidity_pct, "" AS level, late, batch_id, created_at FROM observations`

const obsSelect = `SELECT id, station_id, section_id, observed_at, thickness_mm,
	temperature_c, wind_ms, humidity_pct, level, late, batch_id, created_at FROM observations`

func scanObservation(row rowScanner) (*domain.Observation, error) {
	var o domain.Observation
	var observedAt, created string
	var late int
	var batchID sql.NullInt64
	err := row.Scan(&o.ID, &o.StationID, &o.SectionID, &observedAt, &o.ThicknessMM,
		&o.TemperatureC, &o.WindMS, &o.HumidityPct, &o.Level, &late, &batchID, &created)
	if err != nil {
		return nil, err
	}
	o.ObservedAt = parseTime(observedAt)
	o.CreatedAt = parseTime(created)
	o.Late = late == 1
	if batchID.Valid {
		o.BatchID = &batchID.Int64
	}
	return &o, nil
}

func scanObservations(rows *sql.Rows) ([]domain.Observation, error) {
	var out []domain.Observation
	for rows.Next() {
		o, err := scanObservation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *o)
	}
	return out, rows.Err()
}
