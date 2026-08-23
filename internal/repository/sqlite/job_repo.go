package sqlite

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"icesvc/internal/domain"
)

// JobRepo 后台作业 SQLite 仓储。
type JobRepo struct{ st *Store }

// NewJobRepo 创建作业仓储。
func NewJobRepo(st *Store) *JobRepo { return &JobRepo{st} }

// Enqueue 入队作业；dedupe_key 去重（重复入队返回已存在错误由上层忽略）。
func (r *JobRepo) Enqueue(ctx context.Context, run *domain.JobRun) error {
	var dedupe any
	if run.DedupeKey != "" {
		dedupe = run.DedupeKey
	}
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO job_runs(job_name, kind, payload, status, attempts, max_attempts,
		   next_retry_at, dedupe_key, created_at, updated_at)
		 VALUES(?,?,?,?,0,?,?,?,?,?)`,
		run.JobName, run.Kind, run.Payload, run.Status, run.MaxAttempts,
		fmtTime(run.NextRetryAt), dedupe, fmtTime(run.CreatedAt), fmtTime(run.UpdatedAt))
	if err != nil {
		return mapSQLError(err, "后台作业", "去重键")
	}
	run.ID, _ = res.LastInsertId()
	return nil
}

// GetByDedupeKey 按去重键查询。
func (r *JobRepo) GetByDedupeKey(ctx context.Context, key string) (*domain.JobRun, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, jobSelect+` WHERE dedupe_key=?`, key)
	j, err := scanJob(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return j, err
}

// DueRuns 读取到点待执行/待重试作业。
func (r *JobRepo) DueRuns(ctx context.Context, now time.Time, limit int) ([]domain.JobRun, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		jobSelect+` WHERE status IN (?,?) AND next_retry_at <= ? ORDER BY id LIMIT ?`,
		domain.JobPending, domain.JobFailed, fmtTime(now), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanJobs(rows)
}

// MarkRunning 领取作业。
func (r *JobRepo) MarkRunning(ctx context.Context, id int64) error {
	_, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE job_runs SET status=? WHERE id=?`, domain.JobRunning, id)
	return err
}

// MarkDone 标记完成。
func (r *JobRepo) MarkDone(ctx context.Context, id int64, now time.Time) error {
	_, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE job_runs SET status=?, updated_at=? WHERE id=?`, domain.JobDone, fmtTime(now), id)
	return err
}

// MarkFailed 标记失败并安排下次重试。
func (r *JobRepo) MarkFailed(ctx context.Context, id int64, attempts int, nextRetry time.Time, errMsg string, now time.Time) error {
	_, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE job_runs SET status=?, attempts=?, next_retry_at=?, last_error=?, updated_at=? WHERE id=?`,
		domain.JobFailed, attempts, fmtTime(nextRetry), errMsg, fmtTime(now), id)
	return err
}

// MarkDead 超过最大重试次数，标记死亡（保留审计）。
func (r *JobRepo) MarkDead(ctx context.Context, id int64, errMsg string, now time.Time) error {
	_, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE job_runs SET status=?, last_error=?, updated_at=? WHERE id=?`,
		domain.JobDead, errMsg, fmtTime(now), id)
	return err
}

// GetState 读取扫描游标。
func (r *JobRepo) GetState(ctx context.Context, name string) (string, error) {
	var cursor string
	err := r.st.dbtx(ctx).QueryRowContext(ctx,
		`SELECT cursor FROM job_states WHERE name=?`, name).Scan(&cursor)
	if err == sql.ErrNoRows {
		return "0", nil
	}
	return cursor, err
}

// SetState 写入扫描游标（重启恢复点）。
func (r *JobRepo) SetState(ctx context.Context, name, cursor string, now time.Time) error {
	_, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO job_states(name, cursor, updated_at) VALUES(?,?,?)
		 ON CONFLICT(name) DO UPDATE SET cursor=excluded.cursor, updated_at=excluded.updated_at`,
		name, cursor, fmtTime(now))
	return err
}

// List 作业记录稳定分页。
func (r *JobRepo) List(ctx context.Context, status string, cursor, limit int64) ([]domain.JobRun, error) {
	query := jobSelect + ` WHERE id > ?`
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
	return scanJobs(rows)
}

const jobSelect = `SELECT id, job_name, kind, payload, status, attempts, max_attempts,
	next_retry_at, last_error, dedupe_key, created_at, updated_at FROM job_runs`

func scanJob(row rowScanner) (*domain.JobRun, error) {
	var j domain.JobRun
	var nextRetry, created, updated string
	var dedupe sql.NullString
	err := row.Scan(&j.ID, &j.JobName, &j.Kind, &j.Payload, &j.Status, &j.Attempts,
		&j.MaxAttempts, &nextRetry, &j.LastError, &dedupe, &created, &updated)
	if err != nil {
		return nil, err
	}
	j.NextRetryAt = parseTime(nextRetry)
	j.CreatedAt = parseTime(created)
	j.UpdatedAt = parseTime(updated)
	j.DedupeKey = dedupe.String
	return &j, nil
}

func scanJobs(rows *sql.Rows) ([]domain.JobRun, error) {
	var out []domain.JobRun
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *j)
	}
	return out, rows.Err()
}

// ParseCursor 游标字符串转整数。
func ParseCursor(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}
