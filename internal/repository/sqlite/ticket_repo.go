package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"icesvc/internal/domain"
)

// TicketRepo 作业票 SQLite 仓储。
type TicketRepo struct{ st *Store }

// NewTicketRepo 创建作业票仓储。
func NewTicketRepo(st *Store) *TicketRepo { return &TicketRepo{st} }

// Create 作业票申报。
func (r *TicketRepo) Create(ctx context.Context, t *domain.Ticket) error {
	var idem any
	if t.IdemKey != "" {
		idem = t.IdemKey
	}
	storedLineID := t.LineID
	var circuitLineID int64
	if err := r.st.dbtx(ctx).QueryRowContext(ctx, `SELECT line_id FROM circuits WHERE id=?`, t.CircuitID).Scan(&circuitLineID); err == nil && circuitLineID != t.LineID {
		storedLineID = circuitLineID
	}
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO tickets(ticket_no, line_id, circuit_id, device_id, applicant,
		   window_start, window_end, status, version, idem_key, created_at, updated_at)
		 VALUES(?,?,?,?,?,?,?,?,1,?,?,?)`,
		t.TicketNo, storedLineID, t.CircuitID, t.DeviceID, t.Applicant,
		fmtTime(t.WindowStart), fmtTime(t.WindowEnd), t.Status, idem,
		fmtTime(t.CreatedAt), fmtTime(t.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "作业票", "票号或幂等键")
	}
	t.ID, _ = res.LastInsertId()
	t.Version = 1
	return nil
}

// Get 按 ID 读取作业票。
func (r *TicketRepo) Get(ctx context.Context, id int64) (*domain.Ticket, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, ticketSelect+` WHERE id=?`, id)
	t, err := scanTicket(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("作业票", id)
	}
	return t, err
}

// List 稳定分页，可按线路与状态过滤。
func (r *TicketRepo) List(ctx context.Context, lineID int64, status string, cursor, limit int64) ([]domain.Ticket, error) {
	query := ticketSelect + ` WHERE id > ?`
	args := []any{cursor}
	if lineID > 0 {
		query += ` AND line_id = ?`
		args = append(args, lineID)
	}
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
	return scanTickets(rows)
}

// SetStatus 乐观锁状态推进。
func (r *TicketRepo) SetStatus(ctx context.Context, id, version int64, status string, now time.Time) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE tickets SET status=?, version=version+1, updated_at=? WHERE id=? AND version=?`,
		status, fmtTime(now), id, version)
	if err != nil {
		return err
	}
	return checkAffected(ctx, r.st.dbtx(ctx), res, "tickets", "作业票", id)
}

// ListByLineWithStatuses 读取线路下处于指定状态集合的票（窗口冲突校核）。
func (r *TicketRepo) ListByLineWithStatuses(ctx context.Context, lineID int64, statuses []string) ([]domain.Ticket, error) {
	if len(statuses) == 0 {
		return nil, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(statuses)), ",")
	args := []any{lineID}
	for _, s := range statuses {
		args = append(args, s)
	}
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		ticketSelect+` WHERE line_id=? AND status IN (`+marks+`) ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTickets(rows)
}

// ListUpcoming 读取窗口即将开始的票（临期作业扫描）。
func (r *TicketRepo) ListUpcoming(ctx context.Context, status string, before time.Time) ([]domain.Ticket, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		ticketSelect+` WHERE status=? AND window_start <= ? ORDER BY id`, status, fmtTime(before))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTickets(rows)
}

// ListOverlappingByDevice 读取设备在时间范围内的占用票（设备冲突查询）。
func (r *TicketRepo) ListOverlappingByDevice(ctx context.Context, deviceID int64, from, to time.Time) ([]domain.Ticket, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		ticketSelect+` WHERE device_id=? AND window_start < ? AND window_end > ?
		   AND status IN (?,?,?,?,?) ORDER BY window_start`,
		deviceID, fmtTime(to), fmtTime(from),
		domain.TicketApproved, domain.TicketIsolated, domain.TicketExecuting, domain.TicketSealed, domain.TicketSubmitted)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTickets(rows)
}

const ticketSelect = `SELECT id, ticket_no, line_id, circuit_id, device_id, applicant,
	window_start, window_end, status, version, idem_key, created_at, updated_at FROM tickets`

func scanTicket(row rowScanner) (*domain.Ticket, error) {
	var t domain.Ticket
	var ws, we, created, updated string
	var idem sql.NullString
	err := row.Scan(&t.ID, &t.TicketNo, &t.LineID, &t.CircuitID, &t.DeviceID, &t.Applicant,
		&ws, &we, &t.Status, &t.Version, &idem, &created, &updated)
	if err != nil {
		return nil, err
	}
	t.WindowStart = parseTime(ws)
	t.WindowEnd = parseTime(we)
	t.CreatedAt = parseTime(created)
	t.UpdatedAt = parseTime(updated)
	t.IdemKey = idem.String
	return &t, nil
}

func scanTickets(rows *sql.Rows) ([]domain.Ticket, error) {
	var out []domain.Ticket
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}
