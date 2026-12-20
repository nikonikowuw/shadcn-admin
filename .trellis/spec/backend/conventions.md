# Go 后端工程与分层规范

> 状态：平台基建、服务入口、模块化 `RouteRegistrar` 显式装配与 `auth`/`user`/`role`/`permission`/`auditlog`/`apikey`/`dashboard`/`sysconfig`/`storage`/`asynctask`/`notification`/`mcp` 模块已落地。

## 1. 目录分层与模块边界

- `server/cmd/server/main.go`：极薄启动入口，只负责加载配置、初始化 `app`、监听系统信号与优雅停机。
- `server/internal/app/`：显式手工装配全部依赖、注册路由与管理后台协程生命周期；不使用 Wire 代码生成或 Fx 反射 DI。
- `server/internal/platform/`：纯横切基础设施（`apperr`、`config`、`database`、`httpx`、`i18n`、`logger`、`metrics`、`middleware`、`security`、`ssebroker`、`storage`）；**严禁反向依赖 `server/internal/modules/`**（由 `depguard` 强制拦截）。平台内需要静态 SQL 的包（`middleware` 限流桶、`metrics` River 队列深度）同样各自持有 `queries.sql` 并在 `sqlc.yaml` 注册目标，生成到包私有 `internal/<pkg>db/`。
- `server/internal/modules/<domain>/`：按业务域垂直切片，常规数据模块内聚 `handler.go`、`service.go`、`repo.go`、`dto.go`、`errors.go`、`routes.go`、`i18n.go`（可选）、`locales/`（模块专属错误词条，`embed.FS` 内嵌）、`queries.sql` 与 `internal/<domain>db/`（`sqlc` 生成，由 Go 编译器物理隔离）；纯协议适配模块（如 `mcp`）不持有独立数据库表或 `sqlc` 目标，直接通过窄接口消费下游模块 Service。
- **i18n 归属边界**：`server/internal/platform/i18n` 只提供 `Catalog` / locale 协商机制与平台通用错误码词条；模块错误码词条必须由模块自行内嵌并通过 `LocaleBundles()` 导出，由 `server/internal/app` 显式汇总，严禁在 `platform/i18n/locales/` 中添加模块词条。
- **跨模块协作红线**：模块间仅允许通过 Service 公开方法或显式接口协作，禁止跨模块直接查其他模块的数据表或调用其 Repo。
- **模块内依赖与测试接口边界**：参照 `auth`/`auditlog`/`role`/`apikey`/`mcp` 模块，推荐由消费方定义窄接口（如 `Store`、`UserLister`、`PermissionChecker`），实现方返回具体结构体并隐式满足接口，使业务逻辑可注入内存 Stub 纳入 `make test-unit`（无数据库依赖）；`Handler` 直接依赖 `*Service`，避免逐层套用冗余接口。

## 2. HTTP 路由与参数绑定

- 路由框架使用 **`chi` v5**，保持 100% 标准 `net/http` `http.Handler` 与单一 `r.Context()` 透传。
- 业务 Handler 统一采用 `func(w http.ResponseWriter, r *http.Request) error` 经 `httpx.Wrap` 挂载，禁止在业务 Handler 内散落裸 `w.Write` / `json.NewEncoder`。
- 参数绑定统一走 `httpx.BindJSON[T](r)`（含请求体大小限制防 OOM）与 `httpx.BindQuery[T](r)`，底层复用 `validator/v10`。`BindQuery` 底层使用 `go-playground/form/v4`（`SetTagName("form")`），查询结构体必须使用 `form:"..."` tag，禁止使用 `query:"..."`。

## 3. 配置管理（`koanf/v2` 与 `sysconfig` 双轨边界）

- 使用 **`koanf/v2`** 分层加载静态配置，不使用带全局单例的 Viper。
- 加载优先级（从低到高）：结构体默认值 → `server/configs/config.yaml` → 环境变量覆盖（开发期允许加载 `.env`）。
- 加载后立即执行 `validator/v10` 启动校验，缺失关键配置（如数据库连接串、JWT 密钥）或生产不变量不满足时须在启动阶段 `fail-fast` 退出。
- **静态 vs 动态参数边界**：
  - **必须留在静态配置**：数据库连接、监听地址与超时、可信代理、限流后端选型、CORS/CSRF、存储驱动与 S3 连接、`jwt_secret`/`jwt_issuer`/`cookie_secure` 等密钥与部署拓扑（`sys_configs` 为明文 KV，`IsSensitiveKey` 阻断敏感键公开曝光并驱动审计脱敏）。
  - **已迁入 `sys_configs` 的动态运行策略**：`security.password_*`、`security.login_*`、`security.allowed_email_domains`、`auth.refresh_token_ttl_hours`、`storage.max_upload_bytes`、`storage.max_avatar_bytes`、`storage.default_export_ttl_hours`、`task.artifact_ttl_hours`、`retention.audit_log_days`、`retention.notification_days`（首次启动以当前 `config.Config` 作为 seed 默认值，不覆盖已有值）。
- **类型化读取与兜底契约**：`sysconfig.Service` 提供进程内 30s TTL + generation counter 缓存的 `LookupString`/`LookupBool`/`LookupInt`/`LookupInt64`/`LookupStringSlice`；标量类型格式损坏返回 `found=false` 并回退至 `config.Config` 默认值，`LookupStringSlice` 在已有记录 JSON 损坏时返回错误以保证 `security.allowed_email_domains` 按 fail-closed 拦截注册；跨字段关系约束（`max_avatar_bytes <= max_upload_bytes`、`login_lock_base_seconds <= login_lock_max_seconds`）及危险下限（审计日志保留 `>= 30d`、通知保留 `>= 7d`）在写入校验与后台清理 worker 双重兜底。
- **动态站点 Logo 托管边界**：自定义站点 Logo 归入 `stored_files.category='branding'`（复用光栅图魔数白名单，严禁 SVG，批量删除跳过 `branding`），文件 ID 由系统私有键 `site.logo_file_id` 独占托管（普通参数 CRUD 禁止直接修改 `site.logo_file_id`/`site.logo_url`），`/api/v1/configs/public` 自动派生缓存穿透地址 `site.logo_url=/api/v1/configs/public/logo?v=<file_id>`；匿名读流仅通过专用端点 `GET /api/v1/configs/public/logo`（`OpenBrandingAsset` 强校验 `branding` 分类与安全光栅 MIME，并附 `X-Content-Type-Options: nosniff` 与 `Content-Security-Policy: default-src 'none'`），不放开通用 `/api/v1/files/{id}/download` 鉴权。
- **多副本同步注记**：当前 `sysconfig` 缓存为进程内 30s TTL（未接入 `pg_notify` 广播失效），多副本部署修改策略后最多存在 30s 生效延迟。

## 4. 日志、可观测与后台任务

- 全链路统一使用标准库 **`log/slog`** 结构化日志，并从 `context.Context` 自动注入 `request_id`；禁止在业务代码中调用标准库 `log` 或 `fmt.Print*`。
- 必须暴露 `/healthz`（进程存活）与 `/readyz`（PostgreSQL 探活）端点。
- **Prometheus 可观测性**：`platform/metrics` 拥有进程私有 registry（每个 `App` 独立实例，避免测试全局冲突），默认暴露 `GET /metrics`（文本格式，`server.metrics_enabled` 控制开关、`server.metrics_token` 非空时要求 `Authorization: Bearer <token>`）。内置指标：`tianshu_http_requests_total{method,status,route}`、`tianshu_http_request_duration_seconds`、`tianshu_http_inflight_requests`、`tianshu_rate_limited_total`、`tianshu_audit_log_sync_fallbacks_total`、`tianshu_audit_log_write_failures_total`；抓取时动态采集 `tianshu_sse_subscribers{component}` 与 `tianshu_river_jobs{queue,state}`（2s 超时，查询失败仅记录日志不阻塞抓取）。`middleware.Metrics` 必须包裹 `Recover` 以记录真实 5xx 状态，且 `/metrics` 自身不计入请求指标。
- **限流后端**：`server.rate_limit_backend=memory`（默认，进程内 token bucket，单节点）或 `postgres`（`rate_limit_buckets` 表原子 UPSERT 共享桶，多副本一致；数据库异常时 fail-open 放行并记录日志）。多副本部署必须设为 `postgres`。
- **权限缓存**：`auth.Service` 对 `HasPermission` / `ListUserPermissionCodes` 使用进程内权限快照缓存（每用户一次加载替代每请求 2 条 SQL），最多 10,000 条、30s TTL 兜底；每次鉴权读取 `authz_cache_state.version`，任一副本的角色、权限或用户状态写入递增版本号后本地缓存立即失效，并校验用户仍为 active。角色/权限目录变更经 `role.Service`/`permission.Service` 的 mutation hook 调用 `authSvc.InvalidateAllPermissions`，用户禁用/状态变更/重置密码/角色变更/删除 hook 调用 `authSvc.InvalidateUserPermissions`，保证撤销立即生效。新增会改变有效权限的写路径必须接入对应 hook。
- **审计落库保障**：`auditlog.Recorder` 的异步队列饱和时不丢弃事件，改为在调用方 goroutine 内做有界同步写入（`defaultFallbackTimeout=2s`，`context.WithoutCancel`），仅当同步兜底也失败才计入 `Dropped()` 并记 Error 日志；两种失败路径分别计入 `AuditSyncFallbacks` / `AuditWriteFailures` 指标。
- 后台定期任务（如清理过期 Refresh Token）在 `server/internal/app` 统一注册并监听根 `context.Context` 取消信号，保证优雅退出。

## 5. 文件存储边界

- **驱动选择**：`storage.driver=local`（默认，`local_dir`）或 `s3`（S3 兼容对象存储，`storage.s3.*`：`endpoint`/`region`/`bucket`/`access_key_id`/`secret_access_key`/`path_style`/`prefix`，由 `platform/storage.S3Store` 以手写 AWS SigV4 实现，无 SDK 依赖）。`storage.driver=s3` 时任务产物复用同一后端（`asynctask.NewArtifactStore` 适配任意 `platform/storage.Store`），多副本必须改用 `s3`。配置校验对缺失的 driver 专属必需字段在启动期 fail-fast。
- 文件元数据由 `storage` 模块管理，二进制对象通过 `platform/storage.Store` 保存；头像只能经个人头像流程上传，普通 `/files` 上传不得使用 `avatar` 分类。上传可见性由分类策略决定，头像默认为 `authenticated`，导入、导出和附件默认为 `private`，普通上传请求不得覆盖。`DefaultExportTTL` 只作用于导出文件。
- 对 OOXML 文件，ZIP 签名与扩展名只用于初步识别；写入元数据前还须验证包目录、主内容类型、关系和主 XML 根节点。
