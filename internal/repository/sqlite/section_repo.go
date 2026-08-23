package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"icesvc/internal/domain"
)

// SectionRepo 杆塔区段 SQLite 仓储。
type SectionRepo struct{ st *Store }

// NewSectionRepo 创建区段仓储。
func NewSectionRepo(st *Store) *SectionRepo { return &SectionRepo{st} }

// Create 区段建档。
func (r *SectionRepo) Create(ctx context.Context, s *domain.Section) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO sections(line_id, code, seq_no, start_tower, end_tower, length_km, status, version, created_at, updated_at)
		 VALUES(?,?,?,?,?,?,?,1,?,?)`,
		s.LineID, s.Code, s.SeqNo, s.StartTower, s.EndTower, s.LengthKM, s.Status,
		fmtTime(s.CreatedAt), fmtTime(s.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "杆塔区段", "编码或序号")
	}
	s.ID, _ = res.LastInsertId()
	s.Version = 1
	return nil
}

// Get 按 ID 读取区段。
func (r *SectionRepo) Get(ctx context.Context, id int64) (*domain.Section, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx,
		`SELECT id, line_id, code, seq_no, start_tower, end_tower, length_km, status, version, created_at, updated_at
		 FROM sections WHERE id=?`, id)
	s, err := scanSection(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("杆塔区段", id)
	}
	return s, err
}

// GetByIDs 批量读取区段。
func (r *SectionRepo) GetByIDs(ctx context.Context, ids []int64) ([]domain.Section, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		`SELECT id, line_id, code, seq_no, start_tower, end_tower, length_km, status, version, created_at, updated_at
		 FROM sections WHERE id IN (`+marks+`) ORDER BY seq_no`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSections(rows)
}

// ListByLine 按线路稳定分页。
func (r *SectionRepo) ListByLine(ctx context.Context, lineID, cursor, limit int64) ([]domain.Section, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		`SELECT id, line_id, code, seq_no, start_tower, end_tower, length_km, status, version, created_at, updated_at
		 FROM sections WHERE line_id=? AND id > ? ORDER BY id LIMIT ?`, lineID, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSections(rows)
}

// SetStatus 乐观锁状态更新。
func (r *SectionRepo) SetStatus(ctx context.Context, id, version int64, status string, now time.Time) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE sections SET status=?, version=version+1, updated_at=? WHERE id=? AND version=?`,
		status, fmtTime(now), id, version)
	if err != nil {
		return err
	}
	return checkAffected(ctx, r.st.dbtx(ctx), res, "sections", "杆塔区段", id)
}

func scanSection(row rowScanner) (*domain.Section, error) {
	var s domain.Section
	var created, updated string
	err := row.Scan(&s.ID, &s.LineID, &s.Code, &s.SeqNo, &s.StartTower, &s.EndTower,
		&s.LengthKM, &s.Status, &s.Version, &created, &updated)
	if err != nil {
		return nil, err
	}
	s.CreatedAt = parseTime(created)
	s.UpdatedAt = parseTime(updated)
	return &s, nil
}

func scanSections(rows *sql.Rows) ([]domain.Section, error) {
	var out []domain.Section
	for rows.Next() {
		s, err := scanSection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}
