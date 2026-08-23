package sqlite

import (
	"context"
	"database/sql"
	"time"

	"icesvc/internal/domain"
)

// LineRepo 输电线路 SQLite 仓储。
type LineRepo struct{ st *Store }

// NewLineRepo 创建线路仓储。
func NewLineRepo(st *Store) *LineRepo { return &LineRepo{st} }

// Create 线路建档。
func (r *LineRepo) Create(ctx context.Context, l *domain.Line) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO lines(code, name, voltage_level, region, status, version, created_at, updated_at)
		 VALUES(?,?,?,?,?,1,?,?)`,
		l.Code, l.Name, l.VoltageLevel, l.Region, l.Status, fmtTime(l.CreatedAt), fmtTime(l.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "输电线路", "编码")
	}
	l.ID, _ = res.LastInsertId()
	l.Version = 1
	return nil
}

// Get 按 ID 读取线路。
func (r *LineRepo) Get(ctx context.Context, id int64) (*domain.Line, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx,
		`SELECT id, code, name, voltage_level, region, status, version, created_at, updated_at
		 FROM lines WHERE id=?`, id)
	l, err := scanLine(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("输电线路", id)
	}
	return l, err
}

// List 稳定分页（按主键升序）。
func (r *LineRepo) List(ctx context.Context, status string, cursor, limit int64) ([]domain.Line, error) {
	query := `SELECT id, code, name, voltage_level, region, status, version, created_at, updated_at
		FROM lines WHERE id > ?`
	args := []any{cursor}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY id LIMIT ?`
	args = append(args, limit)
	rows, err := r.st.dbtx(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Line
	for rows.Next() {
		l, err := scanLine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

// SetStatus 乐观锁状态更新（启用/停用）。
func (r *LineRepo) SetStatus(ctx context.Context, id, version int64, status string, now time.Time) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE lines SET status=?, version=version+1, updated_at=? WHERE id=? AND version=?`,
		status, fmtTime(now), id, version)
	if err != nil {
		return err
	}
	return checkAffected(ctx, r.st.dbtx(ctx), res, "lines", "输电线路", id)
}

type rowScanner interface{ Scan(dest ...any) error }

func scanLine(row rowScanner) (*domain.Line, error) {
	var l domain.Line
	var created, updated string
	err := row.Scan(&l.ID, &l.Code, &l.Name, &l.VoltageLevel, &l.Region,
		&l.Status, &l.Version, &created, &updated)
	if err != nil {
		return nil, err
	}
	l.CreatedAt = parseTime(created)
	l.UpdatedAt = parseTime(updated)
	return &l, nil
}

// checkAffected 乐观锁通用判定：0 行更新时区分不存在与版本冲突。
func checkAffected(ctx context.Context, q DBTX, res sql.Result, table, entity string, id int64) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var cnt int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(1) FROM `+table+` WHERE id=?`, id).Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		return domain.NotFound(entity, id)
	}
	return domain.StateConflict(entity, id)
}
