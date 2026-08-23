package sqlite

import (
	"context"
	"database/sql"
	"time"

	"icesvc/internal/domain"
)

// RuleRepo 风险规则版本 SQLite 仓储。
type RuleRepo struct{ st *Store }

// NewRuleRepo 创建规则仓储。
func NewRuleRepo(st *Store) *RuleRepo { return &RuleRepo{st} }

// Create 新建规则版本（draft）。
func (r *RuleRepo) Create(ctx context.Context, rv *domain.RuleVersion) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`INSERT INTO rule_versions(version_no, warn_thickness_mm, alarm_thickness_mm,
		   growth_rate_mm_per_h, max_wind_ms, safe_thickness_mm, status, created_by, created_at)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		rv.VersionNo, rv.WarnThicknessMM, rv.AlarmThicknessMM, rv.GrowthRateMMPerH,
		rv.MaxWindMS, rv.SafeThicknessMM, rv.Status, rv.CreatedBy, fmtTime(rv.CreatedAt))
	if err != nil {
		return mapSQLError(err, "风险规则版本", "版本号")
	}
	rv.ID, _ = res.LastInsertId()
	return nil
}

// Get 按 ID 读取规则版本。
func (r *RuleRepo) Get(ctx context.Context, id int64) (*domain.RuleVersion, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, ruleSelect+` WHERE id=?`, id)
	rv, err := scanRule(row)
	if err == sql.ErrNoRows {
		return nil, domain.NotFound("风险规则版本", id)
	}
	return rv, err
}

// List 稳定分页。
func (r *RuleRepo) List(ctx context.Context, cursor, limit int64) ([]domain.RuleVersion, error) {
	rows, err := r.st.dbtx(ctx).QueryContext(ctx,
		ruleSelect+` WHERE id > ? ORDER BY id LIMIT ?`, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RuleVersion
	for rows.Next() {
		rv, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rv)
	}
	return out, rows.Err()
}

// Enabled 读取当前启用版本，无启用版本时返回 nil。
func (r *RuleRepo) Enabled(ctx context.Context) (*domain.RuleVersion, error) {
	row := r.st.dbtx(ctx).QueryRowContext(ctx, ruleSelect+` WHERE status=? ORDER BY id DESC LIMIT 1`,
		domain.RuleEnabled)
	rv, err := scanRule(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return rv, err
}

// DisableOthers 将其余版本置为 disabled（在启用事务内调用）。
func (r *RuleRepo) DisableOthers(ctx context.Context, id int64) error {
	_, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE rule_versions SET status=? WHERE id != ? AND status=?`,
		domain.RuleDisabled, id, domain.RuleEnabled)
	return err
}

// Enable 启用指定版本（draft 或被替换的 disabled 历史版本均可重新启用）。
// 状态合法性由 EnsureTransition 在调用方保证；此处不做 status 过滤，否则被替换的
// 历史版本（disabled）会因不匹配 draft 而被误判为版本冲突，无法回切。
func (r *RuleRepo) Enable(ctx context.Context, id int64, now time.Time) error {
	res, err := r.st.dbtx(ctx).ExecContext(ctx,
		`UPDATE rule_versions SET status=?, enabled_at=? WHERE id=?`,
		domain.RuleEnabled, fmtTime(now), id)
	if err != nil {
		return err
	}
	return checkAffected(ctx, r.st.dbtx(ctx), res, "rule_versions", "风险规则版本", id)
}

const ruleSelect = `SELECT id, version_no, warn_thickness_mm, alarm_thickness_mm,
	growth_rate_mm_per_h, max_wind_ms, safe_thickness_mm, status, created_by, enabled_at, created_at
	FROM rule_versions`

func scanRule(row rowScanner) (*domain.RuleVersion, error) {
	var rv domain.RuleVersion
	var enabledAt sql.NullString
	var created string
	err := row.Scan(&rv.ID, &rv.VersionNo, &rv.WarnThicknessMM, &rv.AlarmThicknessMM,
		&rv.GrowthRateMMPerH, &rv.MaxWindMS, &rv.SafeThicknessMM, &rv.Status,
		&rv.CreatedBy, &enabledAt, &created)
	if err != nil {
		return nil, err
	}
	rv.EnabledAt = parseTimePtr(enabledAt)
	rv.CreatedAt = parseTime(created)
	return &rv, nil
}
