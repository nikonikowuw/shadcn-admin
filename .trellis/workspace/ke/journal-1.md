# Journal - ke (Part 1)

> AI development session journal
> Started: 2026-12-17

---

## Session 1: Tianshu v1 架构设计访谈与蓝图定稿

<!-- trellis-session: v=3 fp=cd03d24442170aa3 -->

**Date**: 2026-12-17
**Task**: Tianshu v1 架构设计访谈与蓝图定稿
**Branch**: `master`

### Summary

完成 /grill-me 架构拷打，确认 Tianshu v1 全栈母版仓库的架构决议（server/ 与 web/ 同级+根 go.mod、embed.FS 单二进制、PG+sqlc+pgx+goose、chi+httpx、Access JWT+HttpOnly Refresh Cookie、5 层统一错误处理与语义错误码、React+shadcn/ui+react-i18next 中英双语、koanf/v2、.golangci.yml+depguard+Biome+pre-commit+CI、Makefile 快速启动），待进入实施阶段。
Topics: [.trellis/research/tianshu-v1-architecture.md](../../research/tianshu-v1-architecture.md)

### Git Commits

(No associated commits)

### Next Steps

- 确认是否直接按阶段启动 Tianshu v1 骨架搭建。

## Session 2: 立定 Tianshu v1 项目基础规范（.trellis/spec）

<!-- trellis-session: v=3 fp=032550c24ab2e6af -->

**Date**: 2026-12-17
**Task**: 立定 Tianshu v1 项目基础规范（.trellis/spec）
**Branch**: `master`

### Summary

将已确认的 Tianshu v1 架构、Go 后端、数据库、认证安全、前端、中英双语 i18n 与工程质量门禁规范正式固化到 .trellis/spec/（architecture、backend、frontend、engineering 四大规范域，均标记待实现）；原 research 文档保留已否决方案与开放项并标记 superseded 指向 .trellis/spec/index.md。
Topics: [.trellis/spec/index.md](../../spec/index.md)

### Git Commits

(No associated commits)

### Next Steps

- 按阶段 1 开始搭建 Tianshu 工程地基与质量门禁，落地时同步刷新 spec 状态。

## Session 3: 补充 PostgreSQL SQL 与索引规范

<!-- trellis-session: v=3 fp=5a655cb82d16f66a -->

**Date**: 2026-12-17
**Task**: 补充 PostgreSQL SQL 与索引规范
**Branch**: `master`

### Summary

在 .trellis/spec/backend/database.md 补充已确认的 SQL 与索引硬规范：禁止循环查询（ANY 数组批量读、unnest/CopyFrom 批量写）、复杂查询分治（1:1/N:1 用 JOIN，1:N/M:N 分页强制两次查询+内存组装，单条不超过 3 表 JOIN，禁 SELECT *）、外键必建索引/组合索引顺序/局部与表达式索引/CONCURRENTLY/EXPLAIN ANALYZE、分页上限与 Keyset 游标、TIMESTAMPTZ 与严禁长事务。
Topics: [.trellis/spec/backend/database.md](../../spec/backend/database.md)

### Git Commits

(No associated commits)

## Session 4: 锁定数据库主键 ID 为 UUIDv7

<!-- trellis-session: v=3 fp=9cbc39cd21224af4 -->

**Date**: 2026-12-17
**Task**: 锁定数据库主键 ID 为 UUIDv7
**Branch**: `master`

### Summary

在 .trellis/spec/backend/database.md 补充主键规范：业务表主键统一使用 PostgreSQL 原生 UUID 列（16 字节），由 Go 应用层统一通过 google/uuid 的 uuid.NewV7() 生成，不混用随机 UUIDv4 或自增整型主键。
Topics: [.trellis/spec/backend/database.md](../../spec/backend/database.md)

### Git Commits

(No associated commits)

## Session 5: 补充前端浏览器时区自动转换与日期时间格式规范

<!-- trellis-session: v=3 fp=9f4fd5d5aa7fd0ce -->

**Date**: 2026-12-17
**Task**: 补充前端浏览器时区自动转换与日期时间格式规范
**Branch**: `master`

### Summary

补充前后端时间契约与前端展示规范：API 统一输出 UTC RFC3339/ISO-8601 字符串，前端统一经 web/src/lib/datetime.ts（基于原生 Intl）自动按用户浏览器时区与当前语言（zh-CN/en-US）转换和格式化，严禁组件内硬编码固定时区偏移。
Topics: [.trellis/spec/frontend/i18n.md](../../spec/frontend/i18n.md)

### Git Commits

(No associated commits)

## Session 6: 修正 API 响应契约为纯 HTTP 直返 + X-Request-ID 响应头

<!-- trellis-session: v=3 fp=c89fd4ab9d7cbbb2 -->

**Date**: 2026-12-17
**Task**: 修正 API 响应契约为纯 HTTP 直返 + X-Request-ID 响应头
**Branch**: `master`

### Summary

取消 { data, meta, request_id } 外层信封，改为纯 HTTP 协议直返：单资源直返 JSON、无内容操作返回 204 No Content、列表分页返回 { items, pagination }、错误直返 { code, message, details? }，所有响应统一经 X-Request-ID 响应头透传请求 ID；同步更新 api-and-errors.md、frontend/conventions.md 与已否决方案记录。
Topics: [.trellis/spec/architecture/api-and-errors.md](../../spec/architecture/api-and-errors.md)

### Git Commits

(No associated commits)

## Session 7: 确认保留错误 message 并引入后端轻量错误 i18n 作为前端 fallback

<!-- trellis-session: v=3 fp=971515e2e3782e36 -->

**Date**: 2026-12-17
**Task**: 确认保留错误 message 并引入后端轻量错误 i18n 作为前端 fallback
**Branch**: `master`

### Summary

修正 i18n 与错误处理规范：错误响应体保留 message；前端 apiClient 每次请求自动携带 Accept-Language 请求头，后端内置轻量 server/internal/platform/i18n 错误文案翻译包（仅限 API 错误 message，不承载前端 UI 或数据库多语言内容），按请求语言返回对应 message 供前端漏配新 code 时充当同语言 fallback；同步更新 i18n.md、api-and-errors.md、backend/conventions.md、frontend/conventions.md、style-and-quality.md 与 research 记录。
Topics: [.trellis/spec/frontend/i18n.md](../../spec/frontend/i18n.md)

### Git Commits

(No associated commits)


## Session 8: 补齐 Git Commit 与 Code Review 规范（直连 tianshu-review）
<!-- trellis-session: v=3 fp=a779bf4c3707ae52 -->

**Date**: 2026-12-17
**Task**: 补齐 Git Commit 与 Code Review 规范（直连 tianshu-review）
**Branch**: `master`

### Summary

新增 .trellis/spec/engineering/git-workflow.md（Conventional Commits、lefthook commit-msg 正则校验、提交红线、短生命周期特性分支与 Squash Merge）与 .trellis/spec/workflow/review.md（P0/P1/P2 分级、合入准入门槛、Tianshu 5 维必查清单与独立子代理评审纪律，天然对接 tianshu-review 技能），同步更新各级 index.md 与 .trellis/config.yaml。
Topics: [.trellis/spec/workflow/review.md](../../spec/workflow/review.md)

### Git Commits

(No associated commits)


## Session 9: 升级 sqlc 为按业务模块 internal/<domain>db 编译期物理隔离
<!-- trellis-session: v=3 fp=1a685a2d2b84c7d6 -->

**Date**: 2026-12-17
**Task**: 升级 sqlc 为按业务模块 internal/<domain>db 编译期物理隔离
**Branch**: `main`

### Summary

移除共享 server/internal/db/ 目录，改为每个业务模块自持 queries.sql 并经 sqlc.yaml 多目标输出至 server/internal/modules/<domain>/internal/<domain>db/，由 Go 编译器物理阻断跨模块直接调用其他模块 SQL 查询，同时所有模块仍共享 server/migrations/ 单一 Schema 真源；已同步更新 database.md 与 backend/conventions.md 并通过全量单测、lint 与真实 PG 集成测试。
Topics: [.trellis/spec/backend/database.md](../../spec/backend/database.md)

### Git Commits

(No associated commits)


## Session 10: i18n 词条归属模块化：平台保留机制，模块内嵌 locales 并由 app 汇总
<!-- trellis-session: v=3 fp=df21a728e0407670 -->

**Date**: 2026-12-17
**Task**: i18n 词条归属模块化：平台保留机制，模块内嵌 locales 并由 app 汇总
**Branch**: `main`

### Summary

确认并落地后端 i18n 边界：platform/i18n 仅保留 Catalog 机制与平台通用错误码词条（Bundle/LoadBundleFS/DefaultBundles/NewCatalog，重复 Key 启动期 fail-fast）；auth/item 各自通过 //go:embed locales/*.json 持有模块专属词条并导出 LocaleBundles()，由 server/internal/app 的 loadCatalog() 显式汇总；新增模块词条双向覆盖测试与装配测试；web/scripts/check-i18n.mjs 改为扫描平台与所有模块 locales/ 并同步 frontend/i18n.md、api-and-errors.md、backend/conventions.md、style-and-quality.md、AGENTS.md。make check 全绿。
Topics: [.trellis/spec/frontend/i18n.md](../../spec/frontend/i18n.md)

### Git Commits

(No associated commits)


## Session 11: 列表页对齐前端 Spec：系统参数、数据字典、异步任务中心、文件存储
<!-- trellis-session: v=2 fp=8a8f0125cab94c90 -->

**Date**: 2026-12-19
**Task**: 列表页对齐前端 Spec：系统参数、数据字典、异步任务中心、文件存储
**Branch**: `main`

### Summary

将系统参数、数据字典、异步任务中心、文件存储四个列表页统一迁移到 shadcn-admin 标准列表模板：去掉外层 Card、改用 DataTableToolbar（即时搜索 + 分面筛选 + 列显隐）+ 独立 rounded-md border Table（首列 first:ps-2.5、加载/空态占位）+ DataTablePagination，行内操作统一收敛为 MoreHorizontal 下拉菜单；数据字典改为「字典类型 / 字典项」两张标准表并支持管理选项入口，文件删除改用 ConfirmDialog；异步任务 GET /api/v1/tasks 新增 search 关键词（标题/任务类型 ILIKE，转义通配符）并补充真实 PG 集成断言；同步清理中英双语 locale 死键。

### Main Changes

- web/src/features/system/{configs,dicts,tasks,files}/index.tsx, server/internal/modules/asynctask/{dto,service,repo}.go

### Git Commits

(No associated commits)

### Testing

- pnpm run typecheck; eslint; prettier --check; pnpm run i18n:check; vitest system configs/dicts; go test ./internal/modules/asynctask/...; 集成测试 TestIntegrationLifecycleAuthNotifyAndRetry


## Session 12: 文件存储权限与校验修复
<!-- trellis-session: v=3 fp=1cc30b3923158b3a -->

**Date**: 2026-12-19
**Task**: 文件存储权限与校验修复
**Branch**: `main`

### Summary

收紧普通上传的可见性与头像分类，新增存量文件权限回收迁移、OOXML 包结构校验、multipart 失败清理和多批次 GC；配置与实现统一为仅支持本地存储，import 不再套用 export TTL。
Topics: [.trellis/spec/backend/conventions.md](../../spec/backend/conventions.md)

### Main Changes

- 普通 /files 上传固定采用分类可见性，avatar 分类保留给个人头像流程。
- OOXML 上传校验包内容关系，失败对象清理；错误 multipart 不保留已上传记录。
- GC 连续处理有进展的批次，配置只接受 local 驱动。

### Git Commits

(No associated commits)

### Testing

- 未运行测试。


## Session 13: 修复架构评审全部问题：多副本就绪、可观测性与权限缓存
<!-- trellis-session: v=3 fp=331dea8a57818420 -->

**Date**: 2026-12-19
**Task**: 修复架构评审全部问题：多副本就绪、可观测性与权限缓存
**Branch**: `main`

### Summary

按架构分析逐项修复：PG 共享限流桶、S3 兼容存储驱动与产物复用、auth 权限快照缓存 + mutation hook 失效、审计队列饱和同步兜底 + 指标、Prometheus /metrics、go mod tidy、app.go 拆分、River Schema 版本守卫；同时修复过时 storage 测试与 test-int 跨包并发互踩。
Topics: [.trellis/research/multi-replica-observability.md](../../research/multi-replica-observability.md)

### Main Changes

- 新增 rate_limit_buckets 迁移与 sqlc 查询，实现 PostgreSQL 共享 token bucket 限流后端（fail-open），通过 server.rate_limit_backend 开关切换
- 新增 platform/storage S3Store（手写 SigV4），storage.driver 支持 local|s3；任务产物通过 asynctask.StoreAdapter 复用同一 S3 后端
- auth 权限集合 30s TTL 缓存 + InvalidateAllPermissions/InvalidateUserPermissions，接入 role/permission/user mutation hooks
- auditlog Recorder 队列满改为 2s 有界同步兜底，新增 sync fallback/write failure 指标与测试
- 新增 platform/metrics（prometheus client）与 /metrics 端点：HTTP 计数/延迟/并发、429、审计、SSE 订阅数与 River 队列深度
- 拆分 app.go 为 app.go / wire.go / wire_identity.go / adapters.go / catalog.go；go mod tidy 修正 river 依赖分类
- 新增 River Schema 版本守卫测试、S3/限流/权限缓存/指标测试；修正过时 storage 测试与 make test-int -p 1

### Git Commits

(No associated commits)

### Testing

- make check（sqlc vet/diff、golangci-lint、Go 单测、前端 tsc/ESLint/Prettier/i18n/Vitest）通过
- make test-int（TEST_DATABASE_URL 本地 PG，-p 1）全部通过

### Next Steps

- 如后续有真实 MinIO/S3 环境，补一轮 S3 驱动端到端联调（含 virtual-hosted 风格）
- 考虑为 /metrics 增加采集鉴权默认策略或在生产配置校验中提示 metrics_token
