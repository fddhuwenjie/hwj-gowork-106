# 状态转换表

所有状态更新均走乐观锁（`version` 字段），版本不一致返回 `STATE_CONFLICT`。
非法转换返回 `STATE_ILLEGAL`，并写入审计。

## 1. 输电线路 Line

| 当前状态 | 事件 | 目标状态 | 前置条件 |
| --- | --- | --- | --- |
| （无） | 建档 | active | code 唯一 |
| active | 停用 | disabled | 无未关闭作业票/批次 |
| disabled | 启用 | active | — |

## 2. 杆塔区段 Section / 导线回路 Circuit

| 当前状态 | 事件 | 目标状态 | 前置条件 |
| --- | --- | --- | --- |
| （无） | 建档 | active | 所属线路 active；seq_no 同线路唯一 |
| active | 停用 | disabled | 所属线路无未关闭批次（拓扑冻结） |
| disabled | 启用 | active | 同上 |

## 3. 风险规则版本 RuleVersion

| 当前状态 | 事件 | 目标状态 | 前置条件 |
| --- | --- | --- | --- |
| （无） | 新建 | draft | version_no 唯一 |
| draft | 启用 | enabled | 同事务将其余版本置 disabled |
| enabled | 被新版本顶替 | disabled | 由启用事务自动完成 |
| draft | 作废 | disabled | — |

## 4. 作业票 Ticket

| 当前状态 | 事件 | 目标状态 | 前置条件 |
| --- | --- | --- | --- |
| （无） | 申报 | draft | 幂等键去重；线路/回路 active |
| draft | 提交 | submitted | window_end > window_start |
| submitted | 审批通过 | approved | 窗口冲突校核通过（同回路/相邻互感区段） |
| submitted | 驳回 | cancelled | — |
| approved | 作业启用 | isolated | 设备能力覆盖；全部区段隔离+接地已确认且有效期覆盖窗口（事务 T1） |
| isolated | 批次封存 | executing | 创建批次并固化快照（事务 T2） |
| executing | 融冰封存 | sealed | 巡检读数完整且全部达标（事务 T3） |
| sealed | 复电放行 | closed | 复电复核通过并签发许可（事务 T4） |
| draft/submitted/approved | 撤销 | cancelled | — |

## 5. 措施 Measure（隔离/接地）

| 当前状态 | 事件 | 目标状态 | 前置条件 |
| --- | --- | --- | --- |
| （无） | 布置 | applied | 有效期覆盖作业窗口 |
| applied | 确认 | confirmed | 确认人非空 |
| confirmed | 释放 | released | 复电放行后由放行事务执行 |

## 6. 融冰批次 Batch

| 当前状态 | 事件 | 目标状态 | 前置条件 |
| --- | --- | --- | --- |
| （无） | 封存 | executing | 作业票 isolated；快照写入（事务 T2） |
| executing | 复测封存 | sealed | 读数覆盖全部快照区段、时间有序、全部达标（事务 T3） |
| sealed | 复电放行 | completed | 复电复核通过（事务 T4） |
| executing | 失败 | failed | 读数异常/人工标记；进入失败重试队列 |

## 7. 调度许可 Permit

| 当前状态 | 事件 | 目标状态 | 前置条件 |
| --- | --- | --- | --- |
| （无） | 签发 | issued | 复电复核通过（事务 T4）；签发后不受迟到观测影响 |
| issued | 撤销 | revoked | 审计记录撤销人与原因 |
| issued | 到期 | expired | 后台作业按 expires_at 置位 |

## 8. 复电记录 Restoration

| 当前状态 | 事件 | 目标状态 | 前置条件 |
| --- | --- | --- | --- |
| （无） | 申请 | applied | 批次 sealed；幂等键去重 |
| applied | 复核通过 | released | 复核人≠申请人；无 open 预警；读数全部达标（事务 T4） |
| applied | 复核驳回 | rejected | 复核人≠申请人 |

## 9. 预警 Warning

| 当前状态 | 事件 | 目标状态 | 前置条件 |
| --- | --- | --- | --- |
| （无） | 生成 | open | 观测命中启用规则 |
| open | 确认 | acknowledged | — |
| open/acknowledged | 闭环 | closed | 复测达标或复电放行 |

## 10. 后台作业 JobRun

| 当前状态 | 事件 | 目标状态 | 前置条件 |
| --- | --- | --- | --- |
| （无） | 入队 | pending | — |
| pending | 领取 | running | next_retry_at <= now |
| running | 成功 | done | — |
| running | 失败 | failed | attempts+1，指数退避计算 next_retry_at |
| failed | 到点重试 | pending | attempts < max_attempts |
| failed | 放弃 | dead | attempts >= max_attempts，保留审计 |
