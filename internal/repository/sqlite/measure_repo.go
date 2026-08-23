package sqlite

import (
	"context"
	"database/sql"
	"time"

	"icesvc/internal/domain"
)

// MeasureRepo 措施 SQLite 仓储。
type MeasureRepo struct{ st *Store }

// NewMeasureRepo 创建措施仓储。
func NewMeasureRepo(st *Store) *MeasureRepo { return &MeasureRepo{st} }

// Create 布置措施。
func (r *MeasureRepo) Create(ctx context.Context, m *domain.Measure) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO measures(ticket_id, section_id, type, applied_by, applied_at,
		   effective_from, effective_until, status, version, created_at, updated_at)
		 VALUES(?,?,?,?,?,?,?,?,1,?,?)`,
		m.TicketID, m.SectionID, m.Type, m.AppliedBy, fmtTime(m.AppliedAt),
		fmtTime(m.EffectiveFrom), fmtTime(m.EffectiveUntil), m.Status,
		fmtTime(m.CreatedAt), fmtTime(m.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "措施", "关联")
	}
	m.ID, _ = res.LastInsertId()
	m.Version = 1
	return nil
}

// Get 按 ID 读取措施。
func (r *MeasureRepo) Get(ctx context.Context, id int64) (*domain.Measure, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, measureSelect+` WHERE id=?`, id)
	m, err := scanMeasure(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("措施", id)
	}
	return m, err
}

// ListByTicket 列出票的全部措施。
func (r *MeasureRepo) ListByTicket(ctx context.Context, ticketID int64) ([]domain.Measure, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		measureSelect+` WHERE ticket_id=? ORDER BY id DESC`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMeasures(rows)
}

// Confirm 乐观锁确认措施。
func (r *MeasureRepo) Confirm(ctx context.Context, id, version int64, by string, at time.Time) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE measures SET status=?, confirmed_by=?, confirmed_at=?, version=version+1, updated_at=?
		 WHERE id=? AND version=? AND status=?`,
		domain.MeasureConfirmed, by, fmtTime(at), fmtTime(at), id, version, domain.MeasureApplied)
	if err != nil {
		return err
	}
	return checkAffected(ctx, r.st.dbtx(ctx), res, "measures", "措施", id)
}

// ReleaseByTicket 释放票的全部已确认措施（复电放行事务内调用）。
func (r *MeasureRepo) ReleaseByTicket(ctx context.Context, ticketID int64, now time.Time) error {
	_, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE measures SET status=?, version=version+1, updated_at=? WHERE ticket_id=? AND status=?`,
		domain.MeasureReleased, fmtTime(now), ticketID, domain.MeasureConfirmed)
	return err
}

// ListExpiring 读取即将失效且所属票仍未关闭的措施。
func (r *MeasureRepo) ListExpiring(ctx context.Context, before time.Time) ([]domain.Measure, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		`SELECT m.id, m.ticket_id, m.section_id, m.type, m.applied_by, m.applied_at,
		   m.effective_from, m.effective_until, m.confirmed_by, m.confirmed_at, m.status,
		   m.version, m.created_at, m.updated_at
		 FROM measures m JOIN tickets t ON t.id = m.ticket_id
		 WHERE m.status != ? AND m.effective_until <= ?
		   AND t.status IN (?,?,?)
		 ORDER BY m.effective_until`,
		domain.MeasureReleased, fmtTime(before),
		domain.TicketIsolated, domain.TicketExecuting, domain.TicketSealed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMeasures(rows)
}

const measureSelect = `SELECT id, ticket_id, section_id, type, applied_by, applied_at,
	effective_from, effective_until, confirmed_by, confirmed_at, status,
	version, created_at, updated_at FROM measures`

func scanMeasure(row rowScanner) (*domain.Measure, error) {
	var m domain.Measure
	var appliedAt, from, until, created, updated string
	var confirmedAt sql.NullString
	err := row.Scan(&m.ID, &m.TicketID, &m.SectionID, &m.Type, &m.AppliedBy, &appliedAt,
		&from, &until, &m.ConfirmedBy, &confirmedAt, &m.Status, &m.Version, &created, &updated)
	if err != nil {
		return nil, err
	}
	m.AppliedAt = parseTime(appliedAt)
	m.EffectiveFrom = parseTime(from)
	m.EffectiveUntil = parseTime(until)
	m.ConfirmedAt = parseTimePtr(confirmedAt)
	m.CreatedAt = parseTime(created)
	m.UpdatedAt = parseTime(updated)
	return &m, nil
}

func scanMeasures(rows *sql.Rows) ([]domain.Measure, error) {
	var out []domain.Measure
	for rows.Next() {
		m, err := scanMeasure(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

var annotationDesignPolicy_internal_repository_sqlite_measure_repo_go = struct {
	Enabled bool
	Scope string
}{Enabled: true, Scope: "business"}
