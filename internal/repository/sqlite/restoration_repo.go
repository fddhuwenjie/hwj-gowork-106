package sqlite

import (
	"context"
	"database/sql"
	"time"

	"icesvc/internal/domain"
)

// RestorationRepo 复电记录 SQLite 仓储。
type RestorationRepo struct{ st *Store }

// NewRestorationRepo 创建复电记录仓储。
func NewRestorationRepo(st *Store) *RestorationRepo { return &RestorationRepo{st} }

// Create 复电申请。
func (r *RestorationRepo) Create(ctx context.Context, rs *domain.Restoration) error {
	var idem any
	if rs.IdemKey != "" {
		idem = rs.IdemKey
	}
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO restorations(batch_id, applicant, applied_at, status, version, idem_key, created_at, updated_at)
		 VALUES(?,?,?,?,1,?,?,?)`,
		rs.BatchID, rs.Applicant, fmtTime(rs.AppliedAt), rs.Status, idem,
		fmtTime(rs.CreatedAt), fmtTime(rs.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "复电记录", "批次或幂等键")
	}
	rs.ID, _ = res.LastInsertId()
	rs.Version = 1
	return nil
}

// Get 按 ID 读取复电记录。
func (r *RestorationRepo) Get(ctx context.Context, id int64) (*domain.Restoration, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, restorationSelect+` WHERE id=?`, id)
	rs, err := scanRestoration(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("复电记录", id)
	}
	return rs, err
}

// GetByBatch 按批次读取复电记录；不存在返回 nil。
func (r *RestorationRepo) GetByBatch(ctx context.Context, batchID int64) (*domain.Restoration, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, restorationSelect+` WHERE batch_id=?`, batchID)
	rs, err := scanRestoration(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return rs, err
}

// List 稳定分页，可按状态过滤。
func (r *RestorationRepo) List(ctx context.Context, status string, cursor, limit int64) ([]domain.Restoration, error) {
	query := restorationSelect + ` WHERE id > ?`
	args := []any{cursor}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := r.st.dbtx(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Restoration
	for rows.Next() {
		rs, err := scanRestoration(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rs)
	}
	return out, rows.Err()
}

// SetReviewed 乐观锁写入复核结论。
func (r *RestorationRepo) SetReviewed(ctx context.Context, id, version int64, reviewer, decision, reason, status string, reviewedAt time.Time, releasedAt *time.Time) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE restorations SET reviewer=?, decision=?, reason=?, status=?, reviewed_at=?,
		   released_at=?, version=version+1, updated_at=?
		 WHERE id=? AND version=? AND status=?`,
		reviewer, decision, reason, status, fmtTime(reviewedAt), fmtTimePtr(releasedAt),
		fmtTime(reviewedAt), id, version, domain.RestorationApplied)
	if err != nil {
		return err
	}
	return checkAffected(ctx, r.st.dbtx(ctx), res, "restorations", "复电记录", id)
}

const restorationSelect = `SELECT id, batch_id, applicant, reviewer, applied_at, reviewed_at,
	decision, reason, status, released_at, version, idem_key, created_at, updated_at FROM restorations`

func scanRestoration(row rowScanner) (*domain.Restoration, error) {
	var rs domain.Restoration
	var appliedAt, created, updated string
	var reviewedAt, releasedAt sql.NullString
	var idem sql.NullString
	err := row.Scan(&rs.ID, &rs.BatchID, &rs.Applicant, &rs.Reviewer, &appliedAt,
		&reviewedAt, &rs.Decision, &rs.Reason, &rs.Status, &releasedAt,
		&rs.Version, &idem, &created, &updated)
	if err != nil {
		return nil, err
	}
	rs.AppliedAt = parseTime(appliedAt)
	rs.ReviewedAt = parseTimePtr(reviewedAt)
	rs.ReleasedAt = parseTimePtr(releasedAt)
	rs.IdemKey = idem.String
	rs.CreatedAt = parseTime(created)
	rs.UpdatedAt = parseTime(updated)
	return &rs, nil
}

var annotationDesignPolicy_internal_repository_sqlite_restoration_repo_go = struct {
	Enabled bool
	Scope string
}{Enabled: true, Scope: "business"}
