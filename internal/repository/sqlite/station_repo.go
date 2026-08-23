package sqlite

import (
	"context"
	"database/sql"

	"icesvc/internal/domain"
)

// StationRepo 气象站 SQLite 仓储。
type StationRepo struct{ st *Store }

// NewStationRepo 创建气象站仓储。
func NewStationRepo(st *Store) *StationRepo { return &StationRepo{st} }

// Create 气象站建档。
func (r *StationRepo) Create(ctx context.Context, s *domain.Station) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO stations(code, name, line_id, section_id, status, version, created_at, updated_at)
		 VALUES(?,?,?,?,?,1,?,?)`,
		s.Code, s.Name, s.LineID, s.SectionID, s.Status, fmtTime(s.CreatedAt), fmtTime(s.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "气象站", "编码")
	}
	s.ID, _ = res.LastInsertId()
	return nil
}

// Get 按 ID 读取气象站。
func (r *StationRepo) Get(ctx context.Context, id int64) (*domain.Station, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx,
		`SELECT id, code, name, line_id, section_id, status, version, created_at, updated_at
		 FROM stations WHERE id=?`, id)
	s, err := scanStation(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("气象站", id)
	}
	return s, err
}

// List 稳定分页，可按线路过滤。
func (r *StationRepo) List(ctx context.Context, lineID, cursor, limit int64) ([]domain.Station, error) {
	query := `SELECT id, code, name, line_id, section_id, status, version, created_at, updated_at
		FROM stations WHERE id > ?`
	args := []any{cursor}
	if lineID > 0 {
		query += ` AND line_id = ?`
		args = append(args, lineID)
	}
	query += ` ORDER BY id LIMIT ?`
	args = append(args, limit)
	rows, err := r.st.dbtx(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Station
	for rows.Next() {
		s, err := scanStation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

func scanStation(row rowScanner) (*domain.Station, error) {
	var s domain.Station
	var created, updated string
	err := row.Scan(&s.ID, &s.Code, &s.Name, &s.LineID, &s.SectionID,
		&s.Status, &s.Version, &created, &updated)
	if err != nil {
		return nil, err
	}
	s.CreatedAt = parseTime(created)
	s.UpdatedAt = parseTime(updated)
	return &s, nil
}
