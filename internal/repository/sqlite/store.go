// Package sqlite 提供基于 database/sql + 嵌入式 SQLite 的仓储与事务实现。
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"icesvc/internal/audit"
	"icesvc/internal/domain"
)

// DBTX 抽象 *sql.DB 与 *sql.Tx。
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type txKey struct{}

// Store SQLite 存储，实现 repository.TxManager。
type Store struct {
	db *sql.DB
}

// Open 打开（必要时创建）SQLite 文件库；禁止 :memory:。
func Open(path string) (*Store, error) {
	if path == "" || path == ":memory:" {
		return nil, fmt.Errorf("DB_PATH 必须为真实文件路径，禁止 :memory:")
	}
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=foreign_keys(on)&_pragma=journal_mode(wal)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开 SQLite 失败: %w", err)
	}
	// SQLite 单写者：限制连接数避免 database is locked。
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("连接 SQLite 失败: %w", err)
	}
	return &Store{db: db}, nil
}

// Close 关闭存储。
func (s *Store) Close() error { return s.db.Close() }

// Ping 健康检查。
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// DB 暴露底层连接（供只读检查）。
func (s *Store) DB() *sql.DB { return s.db }

// dbtx 返回当前上下文的事务句柄，无事务时返回库连接。
func (s *Store) dbtx(ctx context.Context) DBTX {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok && tx != nil {
		return tx
	}
	return s.db
}

// Execer 实现 repository.TxManager：供审计写入复用调用方事务。
func (s *Store) Execer(ctx context.Context) audit.Execer { return s.dbtx(ctx) }

// InTx 在单个真实 SQLite 事务中执行 fn：出错或 panic 完整回滚。
func (s *Store) InTx(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("提交事务失败: %w", err)
	}
	return nil
}

// fmtTime 统一时间落库格式（UTC 秒）。
func fmtTime(t time.Time) string { return t.UTC().Truncate(time.Second).Format(time.RFC3339) }

// fmtTimePtr 可空时间落库。
func fmtTimePtr(t *time.Time) sql.NullString {
	if t == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: fmtTime(*t), Valid: true}
}

// parseTime 解析落库时间。
func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// parseTimePtr 解析可空时间。
func parseTimePtr(ns sql.NullString) *time.Time {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	t := parseTime(ns.String)
	return &t
}

// mapSQLError 将 SQLite 唯一约束错误映射为领域冲突错误。
func mapSQLError(err error, entity, field string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if contains(msg, "UNIQUE constraint failed") {
		return domain.Newf(domain.CodeConflict, "%s 的 %s 已存在", entity, field)
	}
	if contains(msg, "FOREIGN KEY constraint failed") {
		return domain.Newf(domain.CodeConflict, "%s 引用的对象不存在", entity)
	}
	return err
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
