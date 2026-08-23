package sqlite

import (
	"context"
	"database/sql"

	"icesvc/internal/domain"
)

// CircuitRepo 导线回路 SQLite 仓储。
type CircuitRepo struct{ st *Store }

// NewCircuitRepo 创建回路仓储。
func NewCircuitRepo(st *Store) *CircuitRepo { return &CircuitRepo{st} }

// Create 回路建档（含覆盖区段，须在调用方事务内执行：回路行与区段关联行原子写入）。
func (r *CircuitRepo) Create(ctx context.Context, c *domain.Circuit) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO circuits(line_id, code, name, status, version, created_at, updated_at)
		 VALUES(?,?,?,?,1,?,?)`,
		c.LineID, c.Code, c.Name, c.Status, fmtTime(c.CreatedAt), fmtTime(c.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "导线回路", "编码")
	}
	c.ID, _ = res.LastInsertId()
	c.Version = 1
	// 重复区段已在领域层 Validate 拒绝；此处仍依赖 circuit_sections 主键 (circuit_id, section_id)
	// 兜底，若中途任一关联失败则由调用方事务整体回滚，禁止留下部分数据。
	for i, sid := range c.SectionIDs {
		if _, err := r.st.dbtx(ctx).ExecContext(ctx,
			`INSERT INTO circuit_sections(circuit_id, section_id, order_no) VALUES(?,?,?)`,
			c.ID, sid, i+1); err != nil {
			return mapSQLError(err, "回路区段", "关联")
		}
	}
	return nil
}

// Get 按 ID 读取回路（含覆盖区段 ID）。
func (r *CircuitRepo) Get(ctx context.Context, id int64) (*domain.Circuit, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx,
		`SELECT id, line_id, code, name, status, version, created_at, updated_at
		 FROM circuits WHERE id=?`, id)
	c, err := scanCircuit(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("导线回路", id)
	}
	if err != nil {
		return nil, err
	}
	ids, err := r.SectionIDs(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	c.SectionIDs = ids
	return c, nil
}

// ListByLine 列出线路全部回路。
//
// 区段 ID 必须在外层 rows 关闭后统一读取：库连接 SetMaxOpenConns(1)，
// 外层查询占用唯一连接期间再发起 SectionIDs 查询会自锁等待，故先收集回路再批量取区段。
func (r *CircuitRepo) ListByLine(ctx context.Context, lineID int64) ([]domain.Circuit, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		`SELECT id, line_id, code, name, status, version, created_at, updated_at
		 FROM circuits WHERE line_id=? ORDER BY id`, lineID)
	if err != nil {
		return nil, err
	}
	out, err := scanCircuits(rows)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].SectionIDs, err = r.SectionIDs(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// scanCircuits 扫描并关闭一组回路行。
func scanCircuits(rows *sql.Rows) ([]domain.Circuit, error) {
	defer rows.Close()
	var out []domain.Circuit
	for rows.Next() {
		c, err := scanCircuit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// SectionIDs 读取回路覆盖的区段 ID（按顺序）。
func (r *CircuitRepo) SectionIDs(ctx context.Context, circuitID int64) ([]int64, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		`SELECT section_id FROM circuit_sections WHERE circuit_id=? ORDER BY order_no`, circuitID)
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

// SectionsOfCircuit 读取回路覆盖的区段实体。
func (r *CircuitRepo) SectionsOfCircuit(ctx context.Context, circuitID int64) ([]domain.Section, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		`SELECT s.id, s.line_id, s.code, s.seq_no, s.start_tower, s.end_tower, s.length_km,
		        s.status, s.version, s.created_at, s.updated_at
		 FROM circuit_sections cs JOIN sections s ON s.id = cs.section_id
		 WHERE cs.circuit_id=? ORDER BY cs.order_no`, circuitID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSections(rows)
}

func scanCircuit(row rowScanner) (*domain.Circuit, error) {
	var c domain.Circuit
	var created, updated string
	err := row.Scan(&c.ID, &c.LineID, &c.Code, &c.Name, &c.Status, &c.Version, &created, &updated)
	if err != nil {
		return nil, err
	}
	c.CreatedAt = parseTime(created)
	c.UpdatedAt = parseTime(updated)
	return &c, nil
}
