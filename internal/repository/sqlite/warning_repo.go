package sqlite

import (
	"context"
	"database/sql"
	"time"

	"icesvc/internal/domain"
)

// WarningRepo 覆冰预警 SQLite 仓储。
type WarningRepo struct{ st *Store }

// NewWarningRepo 创建预警仓储。
func NewWarningRepo(st *Store) *WarningRepo { return &WarningRepo{st} }

// Create 生成预警（同一观测唯一）。
func (r *WarningRepo) Create(ctx context.Context, w *domain.Warning) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO warnings(rule_version_id, section_id, observation_id, level, message, status, created_at)
		 VALUES(?,?,?,?,?,?,?)`,
		w.RuleVersionID, w.SectionID, w.ObservationID, w.Level, w.Message, w.Status, fmtTime(w.CreatedAt))
	if err != nil {
		return mapSQLError(err, "覆冰预警", "观测")
	}
	w.ID, _ = res.LastInsertId()
	return nil
}

// Get 按 ID 读取预警。
func (r *WarningRepo) Get(ctx context.Context, id int64) (*domain.Warning, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, warningSelect+` WHERE id=?`, id)
	w, err := scanWarning(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("覆冰预警", id)
	}
	return w, err
}

// List 稳定分页，可按状态与区段过滤。
func (r *WarningRepo) List(ctx context.Context, status string, sectionID, cursor, limit int64) ([]domain.Warning, error) {
	query := warningSelect + ` WHERE id > ?`
	args := []any{cursor}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	if sectionID > 0 {
		query += ` AND section_id = ?`
		args = append(args, sectionID)
	}
	query += ` ORDER BY id LIMIT ?`
	args = append(args, limit)
	rows, err := r.st.dbtx(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Warning
	for rows.Next() {
		w, err := scanWarning(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	return out, rows.Err()
}

// SetStatus 预警状态推进（确认/闭环）。
func (r *WarningRepo) SetStatus(ctx context.Context, id int64, status string, closedAt *time.Time) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE warnings SET status=?, closed_at=? WHERE id=?`, status, fmtTimePtr(closedAt), id)
	if err != nil {
		return err
	}
	return checkAffected(ctx, r.st.dbtx(ctx), res, "warnings", "覆冰预警", id)
}

// CountOpenByLine 统计线路未闭环预警数。
func (r *WarningRepo) CountOpenByLine(ctx context.Context, lineID int64) (int, error) {
	var cnt int
	err := r.st.dbtx(ctx).QueryRowContext(ctx,
		`SELECT COUNT(1) FROM warnings w
		 WHERE w.section_id IN (SELECT section_id FROM batch_sections WHERE batch_id=?)
		   AND w.status IN (?,?)`,
		lineID, domain.WarningOpen, domain.WarningAcknowledged).Scan(&cnt)
	return cnt, err
}

// CloseByLine 闭环线路全部未闭环预警（复电放行时调用）。
func (r *WarningRepo) CloseByLine(ctx context.Context, lineID int64, now time.Time) error {
	_, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE warnings SET status=?, closed_at=?
		 WHERE status IN (?,?)
		   AND section_id IN (SELECT section_id FROM batch_sections WHERE batch_id=?)`,
		domain.WarningClosed, fmtTime(now), domain.WarningOpen, domain.WarningAcknowledged, lineID)
	return err
}

const warningSelect = `SELECT id, rule_version_id, section_id, observation_id, level, message, status, created_at, closed_at
	FROM warnings`

func scanWarning(row rowScanner) (*domain.Warning, error) {
	var w domain.Warning
	var created string
	var closedAt sql.NullString
	err := row.Scan(&w.ID, &w.RuleVersionID, &w.SectionID, &w.ObservationID,
		&w.Level, &w.Message, &w.Status, &created, &closedAt)
	if err != nil {
		return nil, err
	}
	w.CreatedAt = parseTime(created)
	w.ClosedAt = parseTimePtr(closedAt)
	return &w, nil
}
