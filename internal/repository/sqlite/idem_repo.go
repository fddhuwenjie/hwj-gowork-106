package sqlite

import (
	"context"
	"database/sql"
	"time"

	"icesvc/internal/repository"
)

// IdemRepo 幂等键 SQLite 仓储。
type IdemRepo struct{ st *Store }

// NewIdemRepo 创建幂等仓储。
func NewIdemRepo(st *Store) *IdemRepo { return &IdemRepo{st} }

// GetIdem 按 (scope, key) 读取已保存的幂等响应；不同业务作用域各自独立。
func (r *IdemRepo) GetIdem(ctx context.Context, scope, key string) (*repository.IdemRecord, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx,
		`SELECT request_hash, response_body, status_code FROM idempotency_keys WHERE scope=? AND key=? LIMIT 1`,
		scope, key)
	var rec repository.IdemRecord
	err := row.Scan(&rec.RequestHash, &rec.ResponseBody, &rec.StatusCode)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// SaveIdem 按 (scope, key) 保存首个响应；并发冲突时忽略（以先存者为准）。
func (r *IdemRepo) SaveIdem(ctx context.Context, scope, key, reqHash, body string, status int) error {
	_, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT OR IGNORE INTO idempotency_keys(scope, key, request_hash, response_body, status_code, created_at)
		 VALUES(?,?,?,?,?,?)`,
		scope, key, reqHash, body, status, fmtTime(time.Now().UTC()))
	return err
}
