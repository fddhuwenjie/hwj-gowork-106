# 高压输电线路覆冰监测、融冰调度与复电放行服务

单进程 Go 服务：基于 `database/sql` + 嵌入式 SQLite（持久化到 `DB_PATH` 文件，非内存库），
覆盖"监测—预警—融冰—复电"全业务链，提供 HTTP JSON 接口、稳定分页、可重启恢复的后台
作业与三个可操作的中文页面。

## 功能总览

- 线路建档、杆塔区段拓扑维护、导线回路管理（拓扑冻结保护）
- 气象站管理与覆冰观测上报（迟到观测自动归档原批次）
- 风险规则版本管理（全库唯一启用版本，事务切换）
- 覆冰预警扫描生成（游标落库、重启续扫）
- 融冰窗口申报与审批（同回路/相邻互感区段窗口冲突校核，左闭右开）
- 融冰设备能力校核（电压等级、最大长度、最大区段数）
- 停电隔离与接地措施（有效期必须覆盖整个作业窗口）
- 融冰批次封存（冻结拓扑/覆冰/规则/设备快照）
- 巡检读数（按区段与时间顺序完整覆盖）
- 复电申请与复核（四眼原则、风险未消除不得复电）
- 调度许可签发、撤销与到期（后台作业自动失效）
- 每次观测、措施与调度决定写入不可逆审计
- 幂等键去重、乐观锁并发控制、停用对象保留审计

## 快速开始

```bash
# 需要 Go 工具链 go1.26.5（GOTOOLCHAIN=local）
export GOTOOLCHAIN=local

# 运行（默认端口 8080，数据库 ./ice.db）
PORT=8080 DB_PATH=./ice.db go run ./cmd/server

# 健康检查
curl http://localhost:8080/healthz
```

页面入口：

| 页面 | 地址 |
| --- | --- |
| 覆冰预警看板 | http://localhost:8080/ |
| 融冰编排 | http://localhost:8080/orchestration.html |
| 复电风险查询 | http://localhost:8080/restoration.html |

## 测试与构建

```bash
go test ./...   # 全部测试使用真实临时 SQLite 文件
go vet ./...
go build ./...
```

## 配置（环境变量）

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | 8080 | HTTP 监听端口 |
| `DB_PATH` | ./ice.db | SQLite 文件路径（禁止 `:memory:`） |
| `LOG_LEVEL` | info | 日志级别 |
| `WARNING_SCAN_INTERVAL` | 30s | 预警扫描周期 |
| `UPCOMING_SCAN_INTERVAL` | 60s | 临期作业扫描周期 |
| `PERMIT_EXPIRE_INTERVAL` | 60s | 许可到期扫描周期 |
| `RETRY_INTERVAL` | 30s | 失败作业重试周期 |
| `UPCOMING_LEAD_HOURS` | 24 | 临期作业提前量（小时） |
| `PERMIT_TTL_HOURS` | 24 | 调度许可有效期（小时） |
| `MEASURE_EXPIRE_WARN_HOURS` | 4 | 措施失效告警阈值（小时） |
| `JOB_MAX_ATTEMPTS` | 5 | 后台作业最大重试次数 |

## 目录结构

```
cmd/server                 进程入口
internal/config            配置
internal/clock             可注入时钟
internal/logging           结构化 JSON 日志
internal/httpx             路由/统一错误/分页/中间件/幂等
internal/domain            领域类型、状态转换表、纯函数规则
internal/repository        Repository 接口
internal/repository/sqlite SQLite 实现（迁移/事务/乐观锁/幂等/审计）
internal/service           业务编排骨（业务链各阶段）
internal/httpapi           HTTP 处理器与静态页面
internal/jobs              后台作业（预警/临期/到期/重试）
internal/audit             审计写入
docs/                      领域说明、状态转换表、数据模型、接口契约、部署
examples/                  curl 示例脚本
```

## 文档索引

- [领域说明](docs/domain.md)
- [状态转换表](docs/state-transitions.md)
- [数据模型](docs/data-model.md)
- [接口契约](docs/api.md)
- [部署说明](docs/deploy.md)
- [本质评测环境说明](BENZHI_README.md)

## Docker

```bash
# 双架构构建（与 benzhi.Dockerfile 逐字一致的 Dockerfile）
./build_docker.sh hwj-gowork-106:amd64 linux/amd64
./build_docker.sh hwj-gowork-106:arm64 linux/arm64

# 本质评测镜像
./build_benzhi_docker.sh hwj-gowork-106:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-gowork-106:benzhi-arm64 linux/arm64
```
