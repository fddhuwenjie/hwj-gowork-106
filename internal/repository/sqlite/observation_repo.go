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
		obsSelect+` WHERE section_id=? AND id > ? ORDER BY id LIMIT ?`, sectionID, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanObservations(rows)
}

// RecentBySection 读取区段按业务观测时间最近的 N 条观测，
// 按 observed_at 升序返回（末尾为最新样本）。迟到的补录观测即使
// 晚插入（id 大）也因其观测时间靠前而落在窗口之外，不会污染趋势。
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
	// 数据库按观测时间倒序返回，反转为升序，使末尾为最新样本。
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
