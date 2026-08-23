# HTTP JSON 接口契约

- 基础路径：`/api/v1`；全部请求/响应为 JSON；时间统一 RFC3339（UTC）。
- 统一错误：`{"error":{"code":"...","message":"...","details":{...}}}`。
- 分页：keyset 稳定分页，请求 `?cursor=<上次 next_cursor>&limit=<1..100>`，
  响应 `{"items":[...],"next_cursor":"...","has_more":true}`，按主键升序。
- 幂等：创建类接口可在请求头携带 `Idempotency-Key` 或 body 字段 `idempotency_key`；
  重复提交返回首个响应（HTTP 状态与 body 一致，响应头 `X-Idempotent-Replay: true`）。
- 乐观锁：更新类接口 body 必须携带读取到的 `version`，不一致返回 409 `STATE_CONFLICT`。

## 错误码
| code | HTTP | 含义 |
| --- | --- | --- |
| VALIDATION | 400 | 入参校验失败 |
| NOT_FOUND | 404 | 对象不存在 |
| CONFLICT | 409 | 唯一性/引用冲突 |
| STATE_CONFLICT | 409 | 乐观锁版本冲突 |
| STATE_ILLEGAL | 409 | 非法状态转换 |
| WINDOW_CONFLICT | 409 | 同回路/相邻互感区段窗口重叠 |
| CAPABILITY_INSUFFICIENT | 422 | 设备能力不覆盖目标区段 |
| MEASURE_INCOMPLETE | 422 | 隔离/接地未覆盖全程或未确认 |
| RULE_VIOLATION | 422 | 业务规则不满足（风险未消除、四眼原则等） |
| FROZEN | 409 | 拓扑被未关闭批次冻结 |
| INTERNAL | 500 | 内部错误 |

## 健康检查
- `GET /healthz` → `{"status":"ok","time":"..."}`

## 线路与拓扑
- `POST /lines` 建档 `{code,name,voltage_level,region}`
- `GET /lines?status=&cursor=&limit=` 分页
- `GET /lines/{id}`
- `POST /lines/{id}/disable` / `POST /lines/{id}/enable` `{version, actor}`
- `POST /lines/{id}/sections` `{code,seq_no,start_tower,end_tower,length_km}`
- `GET /lines/{id}/sections?cursor=&limit=`
- `POST /sections/{id}/disable` / `enable` `{version, actor}`（FROZEN 校验）
- `POST /lines/{id}/circuits` `{code,name,section_ids:[...]}`
- `GET /lines/{id}/circuits`

## 气象站与观测
- `POST /stations` `{code,name,line_id,section_id}`
- `GET /stations?line_id=`
- `POST /observations` `{station_id,section_id,observed_at,thickness_mm,temperature_c,wind_ms,humidity_pct}`
  - 晚于最近封存批次的观测为迟到观测：自动归档 `batch_id`，不影响已签发许可。
- `GET /observations?section_id=&cursor=&limit=`

## 风险规则与预警
- `POST /rules` `{version_no,warn_thickness_mm,alarm_thickness_mm,growth_rate_mm_per_h,max_wind_ms,safe_thickness_mm,created_by}`
- `POST /rules/{id}/enable` `{actor}`（事务：其余版本置 disabled）
- `GET /rules`、`GET /warnings?status=&section_id=&cursor=&limit=`
- `POST /warnings/{id}/ack` / `POST /warnings/{id}/close` `{actor}`

## 设备与作业票
- `POST /devices` `{code,name,device_type,voltage_level,max_length_km,max_sections}`
- `GET /devices`
- `POST /tickets` `{ticket_no,line_id,circuit_id,device_id,applicant,window_start,window_end}`（幂等）
- `POST /tickets/{id}/submit` `{version,actor}`
- `POST /tickets/{id}/approve` `{version,actor}`（窗口冲突校核）
- `POST /tickets/{id}/cancel` `{version,actor,reason}`
- `GET /tickets?line_id=&status=&cursor=&limit=`

## 措施
- `POST /tickets/{id}/measures` `{section_id,type,applied_by,effective_from,effective_until}`
- `POST /measures/{id}/confirm` `{version,confirmed_by}`
- `GET /tickets/{id}/measures`

## 融冰批次与巡检
- `POST /tickets/{id}/activate` `{version,actor}`（事务 T1：措施齐备校验→作业启用 isolated）
- `POST /tickets/{id}/seal` `{version,actor,idempotency_key}`（事务 T2：封存快照→批次 executing，票 executing）
- `POST /batches/{id}/readings` `{section_id,measured_at,thickness_mm,measured_by}`（时间有序）
- `POST /batches/{id}/seal` `{version,actor}`（事务 T3：读数完整且达标→批次 sealed，票 sealed）
- `POST /batches/{id}/fail` `{version,actor,reason}`（进入失败重试队列）
- `GET /batches?status=&cursor=&limit=`、`GET /batches/{id}`（含快照）

## 复电与许可
- `POST /batches/{id}/restorations` `{applicant,idempotency_key}`（批次 sealed）
- `POST /restorations/{id}/review` `{version,reviewer,approve,reason}`
  （事务 T4：四眼原则+风险校验→签发许可、释放措施、票 closed、批次 completed、预警闭环）
- `POST /permits/{id}/revoke` `{version,actor,reason}`
- `GET /permits?status=&cursor=&limit=`、`GET /restorations?status=`

## 业务查询
- `GET /queries/unfinished-sections` 计划/执行中批次的未完成区段
- `GET /queries/device-conflicts?from=&to=` 设备窗口冲突
- `GET /queries/icing-trend?section_id=&limit=` 覆冰连续增长趋势
- `GET /queries/expiring-measures?within_hours=` 隔离措施即将失效任务
- `GET /queries/restoration-gaps` 复电前置条件缺口

## 页面（同一服务托管）
- `GET /` 覆冰预警看板
- `GET /orchestration.html` 融冰编排
- `GET /restoration.html` 复电风险查询
