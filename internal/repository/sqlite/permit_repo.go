package sqlite

import (
	"context"
	"database/sql"
	"time"

	"icesvc/internal/domain"
)

// PermitRepo 调度许可 SQLite 仓储。
type PermitRepo struct{ st *Store }

// NewPermitRepo 创建许可仓储。
func NewPermitRepo(st *Store) *PermitRepo { return &PermitRepo{st} }

// Create 签发许可。
func (r *PermitRepo) Create(ctx context.Context, p *domain.Permit) error {
	var idem any
	if p.IdemKey != "" {
		idem = p.IdemKey
	}
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO permits(permit_no, batch_id, ticket_id, issued_by, issued_at, expires_at,
		   status, version, idem_key, created_at, updated_at)
		 VALUES(?,?,?,?,?,?,?,1,?,?,?)`,
		p.PermitNo, p.BatchID, p.TicketID, p.IssuedBy, fmtTime(p.IssuedAt), fmtTime(p.ExpiresAt),
		p.Status, idem, fmtTime(p.CreatedAt), fmtTime(p.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "调度许可", "许可号或幂等键")
	}
	p.ID, _ = res.LastInsertId()
	p.Version = 1
	return nil
}

// Get 按 ID 读取许可。
func (r *PermitRepo) Get(ctx context.Context, id int64) (*domain.Permit, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, permitSelect+` WHERE id=?`, id)
	p, err := scanPermit(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("调度许可", id)
	}
	return p, err
}

// GetByBatch 按批次读取许可；不存在返回 nil。
func (r *PermitRepo) GetByBatch(ctx context.Context, batchID int64) (*domain.Permit, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, permitSelect+` WHERE batch_id=? ORDER BY id DESC LIMIT 1`, batchID)
	p, err := scanPermit(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return p, err
}

// List 稳定分页，可按状态过滤。
func (r *PermitRepo) List(ctx context.Context, status string, cursor, limit int64) ([]domain.Permit, error) {
	query := permitSelect + ` WHERE id > ?`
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
	return scanPermits(rows)
}

// SetStatus 乐观锁状态更新（撤销/到期）。
func (r *PermitRepo) SetStatus(ctx context.Context, id, version int64, status, reason string, now time.Time) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE permits SET status=?, revoke_reason=?, version=version+1, updated_at=?
		 WHERE id=? AND version=?`,
		status, reason, fmtTime(now), id, version)
	if err != nil {
		return err
	}
	return checkAffected(ctx, r.st.dbtx(ctx), res, "permits", "调度许可", id)
}

// ListDueExpired 读取已到期仍处 issued 状态的许可。
// 边界包含：到达 expires_at 时刻即视为到期（expires_at <= now），
// 与 domain.Permit.Effective 的 now.Before(expires_at) 语义一致。
func (r *PermitRepo) ListDueExpired(ctx context.Context, now time.Time) ([]domain.Permit, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		permitSelect+` WHERE status=? AND expires_at <= ? ORDER BY expires_at, id`,
		domain.PermitIssued, fmtTime(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPermits(rows)
}

const permitSelect = `SELECT id, permit_no, batch_id, ticket_id, issued_by, issued_at, expires_at,
	status, version, idem_key, revoke_reason, created_at, updated_at FROM permits`

func scanPermit(row rowScanner) (*domain.Permit, error) {
	var p domain.Permit
	var issuedAt, expiresAt, created, updated string
	var idem sql.NullString
	err := row.Scan(&p.ID, &p.PermitNo, &p.BatchID, &p.TicketID, &p.IssuedBy,
		&issuedAt, &expiresAt, &p.Status, &p.Version, &idem, &p.RevokeReason, &created, &updated)
	if err != nil {
		return nil, err
	}
	p.IssuedAt = parseTime(issuedAt)
	p.ExpiresAt = parseTime(expiresAt)
	p.IdemKey = idem.String
	p.CreatedAt = parseTime(created)
	p.UpdatedAt = parseTime(updated)
	return &p, nil
}

func scanPermits(rows *sql.Rows) ([]domain.Permit, error) {
	var out []domain.Permit
	for rows.Next() {
		p, err := scanPermit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}
