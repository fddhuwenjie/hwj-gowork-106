# 数据模型（SQLite）

所有表含 `created_at`（RFC3339）；可变实体含 `version` 乐观锁与 `updated_at`。
审计表 `audits`、观测表 `observations`、读数表 `readings` 只增不改，构成不可逆历史。

## lines 输电线路
| 列 | 类型 | 说明 |
| --- | --- | --- |
| id | INTEGER PK | 自增 |
| code | TEXT UNIQUE | 线路编码 |
| name | TEXT | 名称 |
| voltage_level | TEXT | 电压等级，如 500kV |
| region | TEXT | 辖区 |
| status | TEXT | active/disabled |
| version | INTEGER | 乐观锁 |

## sections 杆塔区段
| 列 | 类型 | 说明 |
| --- | --- | --- |
| id | INTEGER PK | |
| line_id | INTEGER FK | 所属线路 |
| code | TEXT | 区段编码，同线路唯一 UNIQUE(line_id, code) |
| seq_no | INTEGER | 拓扑序号，同线路唯一，相邻序号即互感区段 |
| start_tower / end_tower | TEXT | 起止杆塔号 |
| length_km | REAL | 长度 |
| status / version | | active/disabled；乐观锁 |

## circuits 导线回路 / circuit_sections 回路区段
- circuits：id, line_id, code UNIQUE(line_id, code), name, status, version
- circuit_sections：circuit_id, section_id, order_no，PRIMARY KEY(circuit_id, section_id)

## stations 气象站
id, code UNIQUE, name, line_id, section_id, status, version

## rule_versions 风险规则版本
id, version_no UNIQUE, warn_thickness_mm, alarm_thickness_mm, growth_rate_mm_per_h,
max_wind_ms, safe_thickness_mm（复电安全阈值）, status(draft/enabled/disabled),
enabled_at, created_by

## observations 覆冰观测（只增）
id, station_id, section_id, observed_at, thickness_mm, temperature_c, wind_ms,
humidity_pct, level(none/warn/alarm), late(0/1), batch_id（迟到归档批次，可空）

## warnings 覆冰预警
id, rule_version_id, section_id, observation_id, level, message,
status(open/acknowledged/closed), closed_at

## devices 融冰设备
id, code UNIQUE, name, device_type(dc/ac), voltage_level, max_length_km,
max_sections, status, version

## tickets 作业票
id, ticket_no UNIQUE, line_id, circuit_id, device_id, applicant,
window_start, window_end, status, version, idem_key UNIQUE

## measures 措施
id, ticket_id, section_id, type(isolation/grounding), applied_by, applied_at,
effective_from, effective_until, confirmed_by, confirmed_at,
status(applied/confirmed/released), version

## batches 融冰批次
id, batch_no UNIQUE, ticket_id UNIQUE, line_id, circuit_id, rule_version_id,
device_snapshot TEXT(JSON), topology_snapshot TEXT(JSON), icing_snapshot TEXT(JSON),
status, version, idem_key UNIQUE, sealed_at, completed_at

## batch_sections 批次区段明细（快照的关系化投影，支撑查询）
batch_id, section_id，PRIMARY KEY(batch_id, section_id)

## readings 巡检读数（只增）
id, batch_id, section_id, seq, measured_at, thickness_mm, measured_by

## permits 调度许可
id, permit_no UNIQUE, batch_id, ticket_id, issued_by, issued_at, expires_at,
status(issued/revoked/expired), version, idem_key UNIQUE, revoke_reason

## restorations 复电记录
id, batch_id UNIQUE, applicant, reviewer, applied_at, reviewed_at, decision,
status(applied/released/rejected), released_at, version, idem_key UNIQUE

## audits 审计（只增）
id, entity_type, entity_id, action, actor, detail(JSON), created_at

## idempotency_keys 幂等
key TEXT, scope TEXT, request_hash TEXT, response_body TEXT, status_code INTEGER,
PRIMARY KEY(scope, key)

## job_runs 后台作业 / job_states 扫描游标
- job_runs：id, job_name, kind, payload(JSON), status, attempts, max_attempts,
  next_retry_at, last_error, dedupe_key UNIQUE
- job_states：name PK, cursor, updated_at

## 索引
- observations(section_id, observed_at)、observations(id) 扫描游标
- tickets(circuit_id, window_start, window_end) 冲突校核
- readings(batch_id, section_id, seq)
- warnings(status)
- permits(status, expires_at)
