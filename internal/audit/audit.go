// Package audit 负责写入不可逆审计历史。
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// Entry 一条审计记录。
type Entry struct {
	EntityType string
	EntityID   int64
	Action     string
	Actor      string
	Detail     any
	CreatedAt  time.Time
}

// Execer 抽象 *sql.DB 与 *sql.Tx，使审计可加入调用方事务。
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Record 在调用方事务内追加一条审计记录（只增不改）。
func Record(ctx context.Context, ex Execer, e Entry) error {
	var detail []byte
	if e.Detail != nil {
		b, err := json.Marshal(e.Detail)
		if err != nil {
			return err
		}
		detail = b
	}
	_, err := ex.ExecContext(ctx,
		`INSERT INTO audits(entity_type, entity_id, action, actor, detail, created_at)
		 VALUES(?,?,?,?,?,?)`,
		e.EntityType, e.EntityID, e.Action, e.Actor, string(detail),
		e.CreatedAt.UTC().Format(time.RFC3339))
	return err
}
