# 部署说明

## 环境要求

- Go toolchain：`go1.26.5`（`go.mod` language version `go 1.21`，`GOTOOLCHAIN=local`）
- 运行时无任何外部依赖（SQLite 嵌入式，纯 Go 驱动 `modernc.org/sqlite`，CGO 关闭）
- 支持平台：`linux/amd64`、`linux/arm64`（同时支持 darwin 开发机）

## 本地运行

```bash
export GOTOOLCHAIN=local
go build -o bin/icesvc ./cmd/server
PORT=8080 DB_PATH=/var/lib/icesvc/ice.db ./bin/icesvc
```

- 启动时自动执行幂等迁移（建表）。
- 数据库为真实文件；`DB_PATH=:memory:` 会被拒绝启动。
- 优雅关闭：`SIGINT`/`SIGTERM` 触发，先停止接收请求，再等待后台作业退出。

## Docker 构建（双架构）

```bash
./build_docker.sh <镜像名> linux/amd64
./build_docker.sh <镜像名> linux/arm64
```

`Dockerfile` 与 `benzhi.Dockerfile` 逐字一致，基础镜像固定为
`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`
（`golang:1.26.5-bookworm`），构建期完成依赖下载与编译校验。

## 容器内无网络验收

```bash
docker run --rm -it --network none hwj-gowork-106:benzhi-amd64 bash
# 容器内：
go version                       # go1.26.5
go env GOTOOLCHAIN GOPROXY       # local ...
go test ./...                    # 全部通过（使用真实临时 SQLite 文件）
go vet ./...
go build ./...
```

## 生产部署建议

- 使用命名卷持久化 `DB_PATH` 所在目录；
- 通过环境变量调整后台作业周期与许可 TTL；
- 日志为 JSON 结构化输出，可直接接入日志采集；
- 健康检查接入 `GET /healthz`（含数据库探活）。

## 后台作业与重启恢复

| 作业 | 说明 | 恢复机制 |
| --- | --- | --- |
| warning-scan | 预警扫描 | 游标落库 `job_states`，重启续扫不重复 |
| upcoming-scan | 临期作业提醒 | 提醒记录落库 `job_runs`，去重键幂等 |
| permit-expire | 许可到期 | 按 `expires_at` 扫描，重启后自然继续 |
| job-retry | 失败作业重试 | 指数退避 + 最大次数，重启后按 `next_retry_at` 继续 |
