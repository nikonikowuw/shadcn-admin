# 异步任务中心设计方案

> 状态：本方案首次落地时曾通过 `make check`、真实 PG 集成测试与单二进制 `make build`；后续 ponytail-audit 修复已在工作区完成并加入针对性回归覆盖，但当前变更尚未运行测试或 `make check`，PostgreSQL 集成门禁也因 Docker daemon 不可用无法验证。后续如产生跨模块长期边界，应同步提升至 `.trellis/spec/`。

## 1. 背景与约束

- 本方案面向 `tianshu` 底座，遵守**默认仅依赖 PostgreSQL 17**原则：不引入 Redis 或独立 MQ；任务产物默认写本地磁盘，多副本可配置 S3 兼容存储。
- 复用现有工程契约：UUIDv7 主键、`TIMESTAMPTZ`、显式列名、`sqlc` 每模块独立生成、`goose` 嵌入迁移、纯 HTTP 状态码响应、`{ code, message, details? }` 错误体、前后端对称 `en-US` / `zh-CN` i18n、Access JWT 仅存浏览器内存。默认对象存储为本地磁盘；多副本可选 S3 兼容驱动，不增加默认部署依赖。

## 2. 已确认的核心决策（Q1–Q10）

| 编号 | 决策项 | 已确认结论 | 说明 |
| :--- | :--- | :--- | :--- |
| Q1 | 定位与范围 | 一次性异步任务中心（不含 Cron 调度） | 聚焦用户/API 触发的长耗时异步任务；现有过期 Token 清理继续留在 `server/internal/app` 监听根 `context.Context` |
| Q2 | 队列引擎 | `riverqueue/river` + `riverpgxv5` | 纯 Go 依赖，适配现有 `*pgxpool.Pool` / `pgx.Tx`，PG 端零插件；自带抢锁、退避重试、`LISTEN/NOTIFY` 与优雅停机 |
| Q3 | 数据模型 | 双表分工：`async_tasks` + `river_job` | `river_job` 仅作执行引擎表；`async_tasks` 作管理台唯一领域读模型，与 River Schema 和 `JobCleaner` 保留期解耦 |
| Q4 | 迁移管理 | 纳入 `server/migrations/` 由 `goose` 统一管理 | 导出 River 对应版本 SQL（含函数/触发器/PL/pgSQL 时使用 `-- +goose StatementBegin` / `StatementEnd` 包裹），保持 `server/migrations/` 为唯一 Schema 真相源 |
| Q5 | 结果与产物存储 | `result` JSONB + `ArtifactStore` 窄接口（默认本地磁盘，可选 S3 兼容存储） | 轻量结构化结果存 `async_tasks.result`；文件走 `Put` / `Open` / `Delete` 接口，DB 记录元信息与稳定的每任务 `artifact_key`。新导出 key 为 `audit-operation-logs/<task-id>`；重试时保留已有 key，以兼容旧版随机 bare UUID key。 |
| Q6 | 前端实时更新 | 引入 SSE（`fetch` 流式读取 + `Authorization: Bearer`） | 禁止把 Access JWT 放进 URL query 给原生 `EventSource`；复用 401 Single-Flight 刷新锁；SSE Handler 内使用 `http.NewResponseController(w).SetWriteDeadline(time.Time{})` 精准豁免全局 `WriteTimeout`（默认 `30s`） |
| Q7 | SSE 广播机制 | PG `LISTEN/NOTIFY` + 进程内 Hub 扇出 | Worker 更新状态时发轻量 `pg_notify('async_tasks_events', payload)`；每实例维护 1 条独立 PG `LISTEN` 连接，重连后向活跃连接下发 `resync` 触发前端重拉快照 |
| Q8 | 权限与可见范围 | 个人归属隔离 + 管理员全局视图 | 已登录用户默认可查/取消/下载本人任务（`created_by = currentUser.ID`）；触发业务任务仍校验对应业务权限；管理员通过 `async_task:read_all` / `async_task:manage` 查看与管理全站任务；SSE 按同一规则过滤 |
| Q9 | 部署与队列隔离 | 单二进制默认内嵌 Worker + `task.worker_enabled` + 双队列 | 默认 `true` 保持单二进制交付；预设 `default` 与 `export` 队列独立配置并发数，防大导出队头阻塞；未来拆节点只需配置同一二进制副本 |
| Q10 | 首批内置样板任务 | 审计日志 CSV 导出 | 在 `audit-logs` 页面增加「异步导出 CSV」（校验 `audit_log:read`），投递 `export` 队列，游标分批读取、流式写盘、进度 SSE、取消/重试/下载全链路验证 |

### 实施期确认的细节

- `async_task:read_all` 控制跨用户查看任务；产物跨用户下载单独要求 `async_task:download_all`，`async_task:manage` 仅控制取消与重试。
- 当前默认任务并发为 `default=10`、`export=2`，产物 TTL 为 `24h`，SSE 心跳为 `20s`；Worker 进度更新阈值为进度变化 `>= 2%`、阶段变化或距上次落库 `>= 500ms`。配置默认值可按部署配置覆盖。

## 3. 已否决的备选方案（Rejected）

- **Cron / 周期调度器（Rejected for v1）**：当前不需要动态 Cron、分布式选主与 misfire 补跑。
- **纯内存 goroutine 任务执行（Rejected）**：进程重启丢失排队任务。
- **自研 `FOR UPDATE SKIP LOCKED` 队列（Rejected）**：相比成熟库 `riverqueue/river`，自研需长期维护 Fencing、租约回收、退避与取消竞态；团队选择复用成熟 Go+PG 依赖。
- **直查 `river_job` 单表方案（Rejected）**：RBAC 归属过滤与排序依赖 JSONB 且绕开 `sqlc`，同时受 River `JobCleaner` 历史清理影响。
- **运行时串联调用 `rivermigrate` Go API（Rejected）**：会引入 `goose_db_version` 与 `river_migration` 双迁移链，单独执行 `make migrate-up` 后库表不完整。
- **PG `BYTEA` 大文件产物存储 / v1 仅存 JSONB 无产物下载（Rejected）**：大文件导出增加 PG WAL 与备份压力；仅 JSONB 无法直接承载审计日志 CSV 下载样板。
- **前端条件轮询（Rejected）**：用户明确选择 SSE 实时推送。
- **仅进程内内存 Hub 广播 SSE（Rejected）**：多副本或拆分 Worker 节点后推送会静默失效。
- **原生 `EventSource` + URL query token（Rejected）**：会泄露 Access JWT 到访问日志/代理/Referer，违反项目安全契约。
- **纯 RBAC 全局任务权限（不做个人归属）（Rejected）**：拥有业务导出权限但无 `async_task:read` 的用户将无法查看自己触发的任务。
- **拆分为独立 `cmd/server` + `cmd/worker` 二进制 / 单一 `default` 队列（Rejected）**：破坏单二进制开箱即用或易被慢导出堵死短任务。
- **首版仅交付空底座不接真实导出（Rejected）**：缺乏端到端参考样板。

## 4. 目录与依赖边界（零循环依赖）

```text
server/
  migrations/
    00014_create_river_tables.sql
    00015_create_async_tasks.sql
  internal/
    modules/
      asynctask/
        routes.go
        handler.go
        service.go
        repo.go
        queries.sql
        internal/asynctaskdb/
        dto.go
        errors.go
        i18n.go
        locales/{en-US.json,zh-CN.json}
        artifact_store.go
        broker.go
        worker_runner.go
        river_runtime.go
      auditlog/
        export_task.go          # 游标分批读取 ListForExport + export Job Args/Worker + POST /audit-logs/exports
    app/
      app.go                    # 装配模块、注册 Worker、控制停机顺序与过期产物清理协程
      seed.go                   # 幂等初始化菜单与权限点
      catalog_test.go           # 汇总 asynctask.LocaleBundles()

web/src/features/system/tasks/
  api.ts
  use-task-events.ts
  tasks-page.tsx
  locales/
web/src/features/system/audit-logs/
  # 新增「异步导出 CSV」触发入口
```

依赖方向：`app` → `auditlog` → `asynctask`。`asynctask` 仅暴露 `Submitter`、`ProgressReporter`、`ArtifactStore` 等窄接口，不反向依赖业务模块；`server/internal/platform/` 保持不导入任何业务模块。

## 5. 数据模型与状态机契约

### 5.1 `async_tasks` 表草案（`00015_create_async_tasks.sql`）

```sql
CREATE TABLE async_tasks (
    id                  UUID PRIMARY KEY,
    task_type           TEXT NOT NULL,
    queue_name          TEXT NOT NULL DEFAULT 'default',
    title               TEXT NOT NULL,
    status              TEXT NOT NULL CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'cancelled')),
    progress            SMALLINT NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
    stage               TEXT NOT NULL DEFAULT '',
    params              JSONB NOT NULL DEFAULT '{}'::jsonb,
    result              JSONB,
    error_code          TEXT,
    error_details       JSONB,
    attempt             INTEGER NOT NULL DEFAULT 0,
    max_attempts        INTEGER NOT NULL DEFAULT 3,
    river_job_id        BIGINT,
    artifact_name       TEXT,
    artifact_key        TEXT,
    artifact_mime       TEXT,
    artifact_size       BIGINT,
    artifact_expires_at TIMESTAMPTZ,
    created_by          UUID NOT NULL REFERENCES users(id),
    cancel_requested_at TIMESTAMPTZ,
    started_at          TIMESTAMPTZ,
    finished_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_async_tasks_created_by_created_at
    ON async_tasks (created_by, created_at DESC);

CREATE INDEX idx_async_tasks_status_created_at
    ON async_tasks (status, created_at DESC)
    WHERE status IN ('pending', 'running');

CREATE UNIQUE INDEX idx_async_tasks_river_job_id
    ON async_tasks (river_job_id)
    WHERE river_job_id IS NOT NULL;

CREATE INDEX idx_async_tasks_artifact_expires_at
    ON async_tasks (artifact_expires_at)
    WHERE artifact_key IS NOT NULL;
```

### 5.2 双表一致性规则

1. **同事务入队**：在单个 `pgx.Tx` 内完成 `INSERT async_tasks (status='pending')` → `riverClient.InsertTx` → `UPDATE async_tasks SET river_job_id = $1`。
2. **统一 Worker 封装**：
   - 入口先检查 `cancel_requested_at IS NOT NULL` 或 `status='cancelled'`，命中则直接返回 `nil` 不再重试；
   - 进入执行推进为 `running` 并记录 `attempt` / `started_at`，发出 `pg_notify`；
   - 进度更新做节流：进度变化 `>= 2%`、阶段变化或距上次落库 `>= 500ms` 时写入；
   - 成功落 `succeeded` + `progress=100` + `result` / `artifact_*` + `finished_at`；
   - 可重试失败保持 `pending` 并记录最近 `error_code`；终态失败（耗尽 `MaxAttempts`、`JobCancelError`、panic）由 `worker_runner` 与 River `ErrorHandler` 双重收口；失败更新根据 `cancel_requested_at` 原子选择 `failed` 或 `cancelled`，防止取消竞态把任务留在错误终态或 `running`。
3. **取消与重试**：
   - 取消：先写 `cancel_requested_at = now()`（`pending` 直接转 `cancelled`），再调 `riverClient.JobCancel(ctx, riverJobID)`；若已完成返回 `409 Conflict`。
   - 重试：仅允许 `failed` / `cancelled` 任务，新投递 `river_job` 并重置运行状态、进度、取消标记和 `river_job_id`；已登记的 `artifact_key` 保留供本次重试复用。
4. **产物生命周期**：对象写入前先登记稳定 `artifact_key`；重试优先复用已有 key，只有无 key 的任务才使用 `audit-operation-logs/<task-id>`。仅在任务 `succeeded` 且文件元数据完整时开放下载；成功产物按 `artifact_expires_at` 清理，failed/cancelled intent 超过 24h 后在持有任务行锁时删除并条件清空。成功状态提交结果不确定时保留对象，由后续收敛处理。
5. **停机顺序**：`SIGTERM` → `http.Server.Shutdown`（断开 SSE）→ `riverClient.Stop(stopCtx)` 排空在途任务 → 停止 PG `LISTEN` 与过期产物清理协程 → 关闭 `pgxpool`。

## 6. REST + SSE 契约

| 方法 | 路径 | 权限/隔离 | 说明 |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/tasks` | 已登录（`scope=mine` 本人；`scope=all` 需 `async_task:read_all`） | 分页筛选（`status`、`task_type`、`created_by`） |
| `GET` | `/api/v1/tasks/{id}` | 本人或 `async_task:read_all` | 任务详情 |
| `POST` | `/api/v1/tasks/{id}/cancel` | 本人或 `async_task:manage` | 请求取消（`202` / `409`） |
| `POST` | `/api/v1/tasks/{id}/retry` | 本人或 `async_task:manage` | 重试终态任务（`202` / `409`） |
| `GET` | `/api/v1/tasks/{id}/artifact` | 默认本人（或 `async_task:download_all`） | 流式下载产物 |
| `GET` | `/api/v1/tasks/events` | 已登录（Hub 内按同一归属规则过滤） | 用户级聚合 SSE 流（`fetch` + Bearer） |
| `POST` | `/api/v1/audit-logs/exports` | `audit_log:read` | 创建审计日志 CSV 导出任务（`202`） |

SSE 要点：
- 响应头：`Content-Type: text/event-stream`、`Cache-Control: no-cache`、`X-Accel-Buffering: no`；
- 心跳注释帧（`20s`）与 `LISTEN` 断连重连后广播 `event: resync`；
- 前端每次连接建立/重连或收到 `resync` 时执行 `invalidateQueries(['tasks'])` 补齐 `PG NOTIFY` 不持久化窗口；
- 独立于业务 `pgxpool` 连接生命周期管理 `LISTEN` 专用连接。

## 7. 配置建议与安全红线

当前默认配置（可由部署配置覆盖）：

```yaml
task:
  worker_enabled: true
  default_concurrency: 10
  export_concurrency: 2
  artifact_dir: ./data/task-artifacts
  artifact_ttl: 24h
  sse_heartbeat: 20s
```

必须落实的安全与边界约束：
- **CSV 公式注入防护**：单元格以 `=`、`+`、`-`、`@`、`\t`、`\r` 开头时前置 `'` 转义。
- **产物下载防护**：存储驱动校验 `<namespace>/<uuid>` 或兼容历史 bare UUID 格式，并限制对象根目录/对象 key；新导出使用每任务稳定 key，旧任务重试沿用其已有 key。响应带 `X-Content-Type-Options: nosniff` 与安全 `Content-Disposition: attachment`。
- **IDOR 防护**：查询、取消、重试、下载与 SSE 过滤统一校验 `created_by` 或对应权限点。
- **内存与查询有界**：审计日志导出强制基于 `(created_at, id)` 游标分批读取并流式写盘，禁止无界全量 `SELECT`；CSV 文件上限 256 MiB，超限返回 413。S3 兼容驱动需要把流写入临时文件以计算 SigV4 payload hash，因此临时磁盘预算随 `export_concurrency` 线性增长，默认并发 2 时导出 spool 最多约 512 MiB。
- **过期清理**：在 `server/internal/app` 注册清理协程并监听根 `context.Context`；成功对象到 `artifact_expires_at` 后删除并清空 key，失败/取消任务的未完成 intent 在 24h 宽限期后持锁删除并条件清空。
- **i18n 对称性**：`server/internal/modules/asynctask/locales/{en-US,zh-CN}.json` 与前端词条双向覆盖，通过 `web/scripts/check-i18n.mjs`。

## 8. 实施步骤与验收门禁

1. 引入 `github.com/riverqueue/river` 与 `github.com/riverqueue/river/riverdriver/riverpgxv5`，导出并编写 `00014_create_river_tables.sql`、`00015_create_async_tasks.sql` 及 `sqlc.yaml` target。
2. 实现 `server/internal/modules/asynctask/` 全套纵向切片与单元测试。
3. 在 `config.go`、`app.go`、`seed.go`、`catalog_test.go` 完成装配、停机顺序与过期产物清理。
4. 在 `auditlog` 实现游标分批查询与 `export_task.go`。
5. 实现前端 `fetch` SSE 客户端、`/system/tasks` 页面与 `audit-logs` 导出入口。
6. 补齐真实 PG 集成测试：同事务入队、重试终态收口、取消竞态、越权下载隔离、CSV 流式导出与 `PG NOTIFY` → SSE 推送。
7. 执行 `make sqlc && make check && make test-int` 全绿验收。
