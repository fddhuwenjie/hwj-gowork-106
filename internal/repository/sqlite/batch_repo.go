package sqlite

import (
	"context"
	"database/sql"
	"time"

	"icesvc/internal/domain"
)

// BatchRepo 融冰批次 SQLite 仓储。
type BatchRepo struct{ st *Store }

// NewBatchRepo 创建批次仓储。
func NewBatchRepo(st *Store) *BatchRepo { return &BatchRepo{st} }

// Create 创建批次（封存快照随行写入）。
func (r *BatchRepo) Create(ctx context.Context, b *domain.Batch) error {
	var idem any
	if b.IdemKey != "" {
		idem = b.IdemKey
	}
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO batches(batch_no, ticket_id, line_id, circuit_id, rule_version_id,
		   device_snapshot, topology_snapshot, icing_snapshot, status, version,
		   idem_key, sealed_at, completed_at, created_at, updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,1,?,?,?,?,?)`,
		b.BatchNo, b.TicketID, b.LineID, b.CircuitID, b.RuleVersionID,
		b.DeviceSnapshot, b.TopologySnapshot, b.IcingSnapshot, b.Status, idem,
		fmtTimePtr(b.SealedAt), fmtTimePtr(b.CompletedAt),
		fmtTime(b.CreatedAt), fmtTime(b.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "融冰批次", "批次号或幂等键")
	}
	b.ID, _ = res.LastInsertId()
	b.Version = 1
	return nil
}

// Get 按 ID 读取批次。
func (r *BatchRepo) Get(ctx context.Context, id int64) (*domain.Batch, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, batchSelect+` WHERE id=?`, id)
	b, err := scanBatch(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("融冰批次", id)
	}
	return b, err
}

// GetByTicket 按票读取批次；不存在时返回 nil。
func (r *BatchRepo) GetByTicket(ctx context.Context, ticketID int64) (*domain.Batch, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, batchSelect+` WHERE ticket_id=?`, ticketID)
	b, err := scanBatch(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return b, err
}

// List 稳定分页，可按状态过滤。
func (r *BatchRepo) List(ctx context.Context, status string, cursor, limit int64) ([]domain.Batch, error) {
	query := batchSelect + ` WHERE id > ?`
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
	return scanBatches(rows)
}

// SetStatus 乐观锁状态推进，可同时写入封存/完成时间。
func (r *BatchRepo) SetStatus(ctx context.Context, id, version int64, status string, now time.Time, sealedAt, completedAt *time.Time) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE batches SET status=?, version=version+1, updated_at=?,
		   sealed_at=COALESCE(?, sealed_at), completed_at=COALESCE(?, completed_at)
		 WHERE id=? AND version=?`,
		status, fmtTime(now), fmtTimePtr(sealedAt), fmtTimePtr(completedAt), id, version)
	if err != nil {
		return err
	}
	return checkAffected(ctx, r.st.dbtx(ctx), res, "batches", "融冰批次", id)
}

// AddSections 写入批次覆盖区段（快照明细表）；加入调用方事务以支持整体回滚。
func (r *BatchRepo) AddSections(ctx context.Context, batchID int64, sectionIDs []int64) error {
	for _, sid := range sectionIDs {
		if _, err := r.st.dbtx(ctx).ExecContext(ctx,
			`INSERT INTO batch_sections(batch_id, section_id) VALUES(?,?)`, batchID, sid); err != nil {
			return mapSQLError(err, "批次区段", "关联")
		}
	}
	return nil
}

// SectionIDs 读取批次覆盖区段。
func (r *BatchRepo) SectionIDs(ctx context.Context, batchID int64) ([]int64, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		`SELECT section_id FROM batch_sections WHERE batch_id=? ORDER BY section_id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// FindLateBatch 查找观测时间落于其封存之前的最近批次（迟到观测归档）。
func (r *BatchRepo) FindLateBatch(ctx context.Context, sectionID int64, observedAt time.Time) (*int64, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx,
		`SELECT b.id FROM batches b JOIN batch_sections bs ON bs.batch_id = b.id
		 WHERE bs.section_id=? AND b.sealed_at IS NOT NULL AND b.sealed_at > ?
		 ORDER BY b.sealed_at ASC LIMIT 1`, sectionID, fmtTime(observedAt))
	var id int64
	err := row.Scan(&id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// CountOpenByLine 统计线路未关闭批次数（拓扑冻结判定）。
func (r *BatchRepo) CountOpenByLine(ctx context.Context, lineID int64) (int, error) {
	var cnt int
	err := r.st.dbtx(ctx).QueryRowContext(ctx,
		`SELECT COUNT(1) FROM batches WHERE line_id=? AND status IN (?,?)`,
		lineID, domain.BatchExecuting, domain.BatchSealed).Scan(&cnt)
	return cnt, err
}

// ListUnfinished 读取未关闭批次（计划融冰未完成区段查询）。
func (r *BatchRepo) ListUnfinished(ctx context.Context) ([]domain.Batch, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		batchSelect+` WHERE status IN (?,?) ORDER BY id`, domain.BatchExecuting, domain.BatchSealed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBatches(rows)
}

const batchSelect = `SELECT id, batch_no, ticket_id, line_id, circuit_id, rule_version_id,
	device_snapshot, topology_snapshot, icing_snapshot, status, version, idem_key,
	sealed_at, completed_at, created_at, updated_at FROM batches`

func scanBatch(row rowScanner) (*domain.Batch, error) {
	var b domain.Batch
	var sealedAt, completedAt sql.NullString
	var idem sql.NullString
	var created, updated string
	err := row.Scan(&b.ID, &b.BatchNo, &b.TicketID, &b.LineID, &b.CircuitID, &b.RuleVersionID,
		&b.DeviceSnapshot, &b.TopologySnapshot, &b.IcingSnapshot, &b.Status, &b.Version,
		&idem, &sealedAt, &completedAt, &created, &updated)
	if err != nil {
		return nil, err
	}
	b.IdemKey = idem.String
	b.SealedAt = parseTimePtr(sealedAt)
	b.CompletedAt = parseTimePtr(completedAt)
	b.CreatedAt = parseTime(created)
	b.UpdatedAt = parseTime(updated)
	return &b, nil
}

func scanBatches(rows *sql.Rows) ([]domain.Batch, error) {
	var out []domain.Batch
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}
