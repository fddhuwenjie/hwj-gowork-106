package sqlite

import (
	"context"
	"database/sql"

	"icesvc/internal/domain"
)

// ReadingRepo 巡检读数 SQLite 仓储（只增不改）。
type ReadingRepo struct{ st *Store }

// NewReadingRepo 创建读数仓储。
func NewReadingRepo(st *Store) *ReadingRepo { return &ReadingRepo{st} }

// Create 追加读数。
func (r *ReadingRepo) Create(ctx context.Context, rd *domain.Reading) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO readings(batch_id, section_id, seq, measured_at, thickness_mm, measured_by, created_at)
		 VALUES(?,?,?,?,?,?,?)`,
		rd.BatchID, rd.SectionID, rd.Seq, fmtTime(rd.MeasuredAt), rd.ThicknessMM,
		rd.MeasuredBy, fmtTime(rd.CreatedAt))
	if err != nil {
		return mapSQLError(err, "巡检读数", "关联")
	}
	rd.ID, _ = res.LastInsertId()
	return nil
}

// ListByBatch 按批次读取全部读数（区段、序号升序）。
func (r *ReadingRepo) ListByBatch(ctx context.Context, batchID int64) ([]domain.Reading, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		`SELECT id, batch_id, section_id, seq, measured_at, thickness_mm, measured_by, created_at
		 FROM readings WHERE batch_id=? ORDER BY section_id, seq`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Reading
	for rows.Next() {
		rd, err := scanReading(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rd)
	}
	return out, rows.Err()
}

// LastOfBatch 读取批次最后一条读数（时间顺序校验）。
func (r *ReadingRepo) LastOfBatch(ctx context.Context, batchID int64) (*domain.Reading, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx,
		`SELECT id, batch_id, section_id, seq, measured_at, thickness_mm, measured_by, created_at
		 FROM readings WHERE batch_id=? ORDER BY id DESC LIMIT 1`, batchID)
	rd, err := scanReading(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return rd, err
}

func scanReading(row rowScanner) (*domain.Reading, error) {
	var rd domain.Reading
	var measuredAt, created string
	err := row.Scan(&rd.ID, &rd.BatchID, &rd.SectionID, &rd.Seq, &measuredAt,
		&rd.ThicknessMM, &rd.MeasuredBy, &created)
	if err != nil {
		return nil, err
	}
	rd.MeasuredAt = parseTime(measuredAt)
	rd.CreatedAt = parseTime(created)
	return &rd, nil
}
