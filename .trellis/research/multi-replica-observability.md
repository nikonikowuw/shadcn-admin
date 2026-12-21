# 多副本就绪、可观测性与权限查询优化

> 状态：首次多副本与可观测性基线曾通过 `go test -race ./...`、`go test -p 1 -tags=integration ./...`、`golangci-lint run ./...`、`sqlc vet`/`sqlc diff`、`go mod tidy -diff`、`pnpm --dir web run check`；后续审计修复及本轮 ponytail-audit 变更已在工作区完成，但本轮测试和完整门禁未运行，PostgreSQL 集成门禁受 Docker daemon 不可用限制。

## 1. 背景

针对架构分析中列出的七项问题逐项修复：

| 编号 | 原问题 | 修复 | 关键位置 |
| :--- | :--- | :--- | :--- |
| P0-1 | 限流器为进程内内存桶，多副本共享失效 | 新增 PostgreSQL 共享 token bucket 后端 + `server.rate_limit_backend` 开关 | `platform/middleware/ratelimit_pg.go`、`middleware/queries.sql`、`migrations/00019_create_rate_limit_buckets.sql` |
| P0-1 | 文件与任务产物落本地磁盘，多副本下载 404 | 新增 S3 兼容 `Store`（手写 SigV4，无 SDK），`storage.driver=local\|s3`；`storage.driver=s3` 时任务产物复用同一后端 | `platform/storage/s3.go`、`modules/asynctask/artifact_store.go`（`StoreAdapter`）、`app/adapters.go` |
| P0-2 | 权限校验每请求 2 条 SQL，`RequireAnyPermission` 放大到 2N 条 | `auth.Service` 增加 30s TTL 有界权限快照；PostgreSQL 共享版本号传播多副本变更失效 | `modules/auth/permission_cache.go`、`migrations/00026_auth_security_state.sql` |
| P1-1 | 审计队列满时静默丢弃 | 队列饱和进入调用方有界同步回退；异步与回退写入最多重试 3 次。`Dropped()` 覆盖 ID 生成失败与所有最终未持久化事件；独立记录回退调用和最终写失败 | `modules/auditlog/recorder.go` |
| P1-2 | 无可观测性指标端点 | 新增 `platform/metrics`（prometheus client_golang）+ `GET /metrics`，HTTP 计数/延迟/并发、429、审计兜底与失败、SSE 订阅数、River 队列深度 | `platform/metrics/`、`platform/middleware/metrics.go`、`app/routes.go` |
| P1-3 | `go.mod` 未 tidy（river 直接依赖标成 indirect） | `go mod tidy` 修正并加入新依赖 | `go.mod` / `go.sum` |
| P2-1 | `app.go` 500 行装配中枢 | 拆分为 `app.go`（基础设施/生命周期）、`wire.go`（模块装配与跨模块 hook）、`wire_identity.go`、`adapters.go`、`catalog.go` | `server/internal/app/` |
| P2-2 | River Schema 锁定依赖手工同步 | 新增 `TestRiverMigrationVersionsMatchLibrary` 对比 `00014` 版本列表与 `rivermigrate.AllVersions()` | `server/migrations/river_schema_test.go` |

额外发现并修复：`server/internal/modules/storage/handler_test.go` 的「超大 avatar 返回 413」用例已过时（handler 明确拒绝经 `/files` 上传 avatar），改为验证 400 + 用 attachment 验证 413；`make test-int` 增加 `-p 1`，因为各包集成测试共用同一测试库并 `TRUNCATE ... CASCADE`，并行运行会互相破坏（此前偶发 FK 冲突）。

## 2. 已确认的核心决策

- **限流共享桶**：`rate_limit_buckets(bucket_key TEXT PRIMARY KEY, tokens DOUBLE PRECISION, updated_at TIMESTAMPTZ)`，`TakeRateLimitToken` 用单条 `INSERT ... ON CONFLICT ... WHERE tokens >= 1 RETURNING` 完成原子扣减（无行返回即 `pgx.ErrNoRows` → 拒绝）；每 5 分钟清理 10 分钟未更新的桶。默认 `memory` 保持单节点零额外 DB 往返；多副本必须配置 `postgres`。**后端错误 fail-open 放行并记录 Warn**，避免限流依赖故障放大为整站不可用。
- **对象存储 S3 适配器**：不引入 AWS/MinIO SDK，纯标准库实现 SigV4（`host`、`content-type`、全部 `x-amz-*` 头与 payload hash 参与签名），支持 path-style / virtual-hosted 与可选 key prefix；`Put` 先落临时文件计算长度与 SHA-256 再签名上传；对象键沿用 `<namespace>/<uuid>` 校验与 `ErrInvalidKey` 语义；404→`ErrNotFound`、413→`ErrTooLarge`。S3 配置缺字段在 `config.Validate` 启动期 fail-fast，生产环境要求 HTTPS（`storage.local_dir` 仅在 `driver=local` 必填）。
- **权限缓存失效**：缓存快照不可变，单副本容量上限 10,000；30s TTL 兜底，应用内 RBAC 与用户状态变更递增 PostgreSQL 共享版本号，每个鉴权检查读取该版本以使其他副本丢弃旧快照。`role`/`permission` 写操作全局失效；用户变更在当前副本按用户清除并递增共享版本（其他副本清除全量）；`ListUserPermissionCodes` 返回排序后的稳定顺序。
- **登录失败锁定与首次初始化**：失败计数按 `(email, clientIP)` 的 SHA-256 键保存在 PostgreSQL，锁定策略可动态调整并由清理 Worker 删除过期条目；初始化完成标记持久化于 `system_setup_state`，在首个超级管理员创建事务中加锁并置位，管理员删除不会重新开放公共 Setup。
- **审计兜底**：队列饱和时以 `context.WithoutCancel(ctx)` 做 2s 有界同步回退；异步和回退写入都最多尝试 3 次，按 25ms 递增退避。`Dropped()` 统计所有最终未持久化事件（包括 UUIDv7 生成失败、异步重试耗尽、回退写入失败）；`AuditSyncFallbacks` 统计回退路径调用，`AuditWriteFailures` 统计最终无法持久化事件。
- **指标端点**：`platform/metrics.New()` 每 `App` 一个私有 registry（测试不冲突）；`/metrics` 挂载在 `/api/v1` 之外，跳过限流、审计与 `AccessLog` Info 级（归入 probe 路径），抓取请求自身不计数；`server.metrics_token` 非空时用常量时间比较校验 Bearer。`middleware.Metrics` 包在 `Recover` 外层以记录真实 5xx，路由标签取 chi `RoutePattern`（`unmatched` 兜底）；响应包装实现 `Unwrap()` 保留 SSE `ResponseController` 能力。抓取时动态采集：SSE 订阅数（`tianshu_sse_subscribers{component}`）与 River 非终态任务数（`tianshu_river_jobs{queue,state}`，2s 超时，失败只记日志）。
- **测试隔离**：`make test-int` 固定 `-p 1` 串行执行包；新增 PG 限流集成测试与 S3 契约测试（httptest 伪 S3 独立复核 SigV4 签名）。

## 3. 已否决 / 仍保留的取舍

- **Redis 限流（Rejected）**：违反「默认单一外部依赖 PostgreSQL」原则；PG 原子 UPSERT 已满足多副本一致性，代价是 `rate_limit_backend=postgres` 时每个 API 请求多一次 DB 往返（单节点默认 `memory` 不受影响）。
- **引入 AWS/MinIO Go SDK（Rejected）**：需要覆盖的仅 Put/Get/Head/Delete 四个操作，手写 SigV4 约 200 行且便于保持「零 SDK + 单二进制」体积。
- **任务产物走 PG `BYTEA`（保持 Rejected）**：沿用 async-task-center 研究结论；多副本共享改由 S3 驱动解决。
- **S3 virtual-hosted 端到端测试**：单测仅验证 URL 构造；真实环境建议默认 `path_style=true`（MinIO/R2 兼容），AWS 新桶可按需关闭。
- **默认配置仍为单节点**：`memory` + `local` 默认不变，避免给单机部署增加额外依赖；多副本部署清单写入 README 与 spec。
