package sqlite

import (
	"context"
	"database/sql"
)

// schema 全量建表 DDL，幂等执行。
const schema = `
CREATE TABLE IF NOT EXISTS lines (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  voltage_level TEXT NOT NULL,
  region TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sections (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  line_id INTEGER NOT NULL REFERENCES lines(id),
  code TEXT NOT NULL,
  seq_no INTEGER NOT NULL,
  start_tower TEXT NOT NULL,
  end_tower TEXT NOT NULL,
  length_km REAL NOT NULL,
  status TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(line_id, code),
  UNIQUE(line_id, seq_no)
);

CREATE TABLE IF NOT EXISTS circuits (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  line_id INTEGER NOT NULL REFERENCES lines(id),
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  status TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(line_id, code)
);

CREATE TABLE IF NOT EXISTS circuit_sections (
  circuit_id INTEGER NOT NULL REFERENCES circuits(id),
  section_id INTEGER NOT NULL REFERENCES sections(id),
  order_no INTEGER NOT NULL,
  PRIMARY KEY(circuit_id, section_id)
);

CREATE TABLE IF NOT EXISTS stations (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  line_id INTEGER NOT NULL REFERENCES lines(id),
  section_id INTEGER NOT NULL REFERENCES sections(id),
  status TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS rule_versions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  version_no TEXT NOT NULL UNIQUE,
  warn_thickness_mm REAL NOT NULL,
  alarm_thickness_mm REAL NOT NULL,
  growth_rate_mm_per_h REAL NOT NULL,
  max_wind_ms REAL NOT NULL,
  safe_thickness_mm REAL NOT NULL,
  status TEXT NOT NULL,
  created_by TEXT NOT NULL DEFAULT '',
  enabled_at TEXT,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS observations (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  station_id INTEGER NOT NULL REFERENCES stations(id),
  section_id INTEGER NOT NULL REFERENCES sections(id),
  observed_at TEXT NOT NULL,
  thickness_mm REAL NOT NULL,
  temperature_c REAL NOT NULL,
  wind_ms REAL NOT NULL,
  humidity_pct REAL NOT NULL,
  level TEXT NOT NULL,
  late INTEGER NOT NULL DEFAULT 0,
  batch_id INTEGER,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_obs_section ON observations(section_id, observed_at);

CREATE TABLE IF NOT EXISTS warnings (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  rule_version_id INTEGER NOT NULL REFERENCES rule_versions(id),
  section_id INTEGER NOT NULL REFERENCES sections(id),
  observation_id INTEGER NOT NULL UNIQUE REFERENCES observations(id),
  level TEXT NOT NULL,
  message TEXT NOT NULL,
  status TEXT NOT NULL,
  created_at TEXT NOT NULL,
  closed_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_warnings_status ON warnings(status);

CREATE TABLE IF NOT EXISTS devices (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  device_type TEXT NOT NULL,
  voltage_level TEXT NOT NULL,
  max_length_km REAL NOT NULL,
  max_sections INTEGER NOT NULL,
  status TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tickets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ticket_no TEXT NOT NULL UNIQUE,
  line_id INTEGER NOT NULL REFERENCES lines(id),
  circuit_id INTEGER NOT NULL REFERENCES circuits(id),
  device_id INTEGER NOT NULL REFERENCES devices(id),
  applicant TEXT NOT NULL,
  window_start TEXT NOT NULL,
  window_end TEXT NOT NULL,
  status TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  idem_key TEXT UNIQUE,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tickets_line ON tickets(line_id, status);
CREATE INDEX IF NOT EXISTS idx_tickets_device ON tickets(device_id, window_start, window_end);

CREATE TABLE IF NOT EXISTS measures (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ticket_id INTEGER NOT NULL REFERENCES tickets(id),
  section_id INTEGER NOT NULL REFERENCES sections(id),
  type TEXT NOT NULL,
  applied_by TEXT NOT NULL,
  applied_at TEXT NOT NULL,
  effective_from TEXT NOT NULL,
  effective_until TEXT NOT NULL,
  confirmed_by TEXT NOT NULL DEFAULT '',
  confirmed_at TEXT,
  status TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_measures_ticket ON measures(ticket_id);
CREATE INDEX IF NOT EXISTS idx_measures_until ON measures(effective_until);

CREATE TABLE IF NOT EXISTS batches (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  batch_no TEXT NOT NULL UNIQUE,
  ticket_id INTEGER NOT NULL UNIQUE REFERENCES tickets(id),
  line_id INTEGER NOT NULL REFERENCES lines(id),
  circuit_id INTEGER NOT NULL REFERENCES circuits(id),
  rule_version_id INTEGER NOT NULL,
  device_snapshot TEXT NOT NULL,
  topology_snapshot TEXT NOT NULL,
  icing_snapshot TEXT NOT NULL,
  status TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  idem_key TEXT UNIQUE,
  sealed_at TEXT,
  completed_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS batch_sections (
  batch_id INTEGER NOT NULL REFERENCES batches(id),
  section_id INTEGER NOT NULL REFERENCES sections(id),
  PRIMARY KEY(batch_id, section_id)
);

CREATE TABLE IF NOT EXISTS readings (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  batch_id INTEGER NOT NULL REFERENCES batches(id),
  section_id INTEGER NOT NULL REFERENCES sections(id),
  seq INTEGER NOT NULL,
  measured_at TEXT NOT NULL,
  thickness_mm REAL NOT NULL,
  measured_by TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_readings_batch ON readings(batch_id, section_id, seq);

CREATE TABLE IF NOT EXISTS permits (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  permit_no TEXT NOT NULL UNIQUE,
  batch_id INTEGER NOT NULL REFERENCES batches(id),
  ticket_id INTEGER NOT NULL REFERENCES tickets(id),
  issued_by TEXT NOT NULL,
  issued_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  status TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  idem_key TEXT UNIQUE,
  revoke_reason TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_permits_status_exp ON permits(status, expires_at);

CREATE TABLE IF NOT EXISTS restorations (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  batch_id INTEGER NOT NULL UNIQUE REFERENCES batches(id),
  applicant TEXT NOT NULL,
  reviewer TEXT NOT NULL DEFAULT '',
  applied_at TEXT NOT NULL,
  reviewed_at TEXT,
  decision TEXT NOT NULL DEFAULT '',
  reason TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  released_at TEXT,
  version INTEGER NOT NULL DEFAULT 1,
  idem_key TEXT UNIQUE,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audits (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  entity_type TEXT NOT NULL,
  entity_id INTEGER NOT NULL,
  action TEXT NOT NULL,
  actor TEXT NOT NULL DEFAULT '',
  detail TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audits_entity ON audits(entity_type, entity_id);

CREATE TABLE IF NOT EXISTS idempotency_keys (
  scope TEXT NOT NULL,
  key TEXT NOT NULL,
  request_hash TEXT NOT NULL,
  response_body TEXT NOT NULL,
  status_code INTEGER NOT NULL,
  created_at TEXT NOT NULL,
  PRIMARY KEY(scope, key)
);

CREATE TABLE IF NOT EXISTS job_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_name TEXT NOT NULL,
  kind TEXT NOT NULL,
  payload TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0,
  max_attempts INTEGER NOT NULL DEFAULT 5,
  next_retry_at TEXT NOT NULL,
  last_error TEXT NOT NULL DEFAULT '',
  dedupe_key TEXT UNIQUE,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_job_runs_due ON job_runs(status, next_retry_at);

CREATE TABLE IF NOT EXISTS job_states (
  name TEXT PRIMARY KEY,
  cursor TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
`

// Migrate 执行全量建表迁移（幂等）。
func Migrate(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, schema)
	return err
}
