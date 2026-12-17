---
status: superseded
superseded_by: .trellis/spec/index.md
---

# Tianshu v1 架构访谈记录与已否决方案

> 状态：已确认的当前规范已提升至 [.trellis/spec/index.md](../spec/index.md)（待实现，尚未编写业务代码）。本文件仅保留选型过程中**已否决的备选方案（Rejected）**与待实施阶段细化的开放项，避免后续会话重复踩坑。

## 1. 已提升至 Spec 的规范位置

- 架构总览与 API/错误处理：[.trellis/spec/architecture/index.md](../spec/architecture/index.md)
- Go 后端、数据库与认证安全：[.trellis/spec/backend/index.md](../spec/backend/index.md)
- 前端架构与中英双语 i18n：[.trellis/spec/frontend/index.md](../spec/frontend/index.md)
- 代码风格、静态守卫、测试与 CI：[.trellis/spec/engineering/index.md](../spec/engineering/index.md)

## 2. 已否决的备选方案（Rejected — 勿在无新依据时重试）

- **业务 CRUD 代码生成器（Rejected）**：在 AI Agent 辅助开发模式下，生成 Handler/Service/前端 CRUD 样板无必要且僵化；但保留 `sqlc` 作为 SQL 编译期类型校验器。
- **外部可升级 SDK 底座包 / 交互式 CLI 拼装器（Rejected）**：增加跨版本兼容与特性组合矩阵维护负担，且对 AI Agent 造成黑盒上下文障碍。
- **线上 Node.js SSR 双运行时（Rejected）**：不适合单二进制开箱即用定位。
- **L3 重型企业后台全家桶（Rejected）**：强耦合动态菜单/字典/RBAC 后台会拖累非后台类衍生项目。
- **SQLite + PostgreSQL 双数据库方言兼容（Rejected）**：维护两套 SQL 迁移与并发锁语义成本高，易出现本地通过、生产失败。
- **GORM / Ent / `sqlx` 作为默认数据层（Rejected）**：在 PostgreSQL 单一默认前提下，`pgx/v5` 原生已覆盖 `sqlx` 能力；GORM 存在零值更新与隐式 N+1 暗礁；Ent 带来重度生成物与图 DSL 负担。
- **Gin 作为默认路由框架（Rejected）**：与标准 `net/http` 双 Context 割裂，且易出现漏 `return`/`c.Abort()` 错误流陷阱。
- **Wire / Fx 依赖注入（Rejected）**：Wire 依赖 codegen，Fx 依赖运行时反射魔法；单体项目采用 `internal/app` 显式手工装配更透明。
- **纯 `localStorage` 存 JWT / 纯 Cookie Session 不支持 Bearer（Rejected）**：`localStorage` 易受 XSS 窃取；纯 Cookie Session 不利于未来扩展 App/小程序/CLI，因此选用短效内存 Access JWT + `HttpOnly` Refresh Cookie。
- **全 HTTP 200 包装信封、成功响应套 `{ data, meta, request_id }` 外壳与分段数字错误码（Rejected）**：破坏浏览器/TanStack Query/401 拦截器/监控的语义化状态码生态；`{ data }` 外壳与 `204 No Content` 冲突且增加分页拆包复杂度，`request_id` 已在 `X-Request-ID` 响应头中传递，无需在响应体重复；数字码可读性差。
- **纯环境变量配置（放弃结构化配置文件）（Rejected）**：母版衍生出的复杂业务未来需要结构化嵌套配置，故采用 `koanf/v2` 分层加载并保留环境变量最高优先级。
- **`backend/` 独立 `go.mod` + 构建期拷贝 `web/dist`（Rejected）**：需额外维护拷贝胶水并增加根目录 `gopls`/CLI 摩擦，改用 `server/` 与 `web/` 同级 + 根目录 `go.mod`。
- **重度后端 UI 文案 / 数据库多语言内容表 i18n（Rejected；注：已采纳轻量后端错误 `message` i18n）**：早期曾拟彻底不做后端翻译，后经确认保留错误响应 `message` 并由后端按 `Accept-Language` 返回对应语言错误文案，供前端漏配新 `code` 时作同语言 fallback；但后端仍不承载前端 UI 文案或数据库多语言内容表。
- **v1 引入 Redis / MinIO / SMTP / 独立 MQ（Rejected）**：放大立项冷启动与部署成本，v1 严格保持仅依赖 PostgreSQL。

## 3. 待实施阶段细化的开放项

- PostgreSQL 具体表结构 DDL 与索引设计（`users`、`refresh_tokens`、`items`）。
- 最低 Go / Node 版本要求、Docker 基础镜像选型及 pre-commit 工具（`lefthook` vs 原生 `.githooks`）最终选定。
- 实际编码排期与分阶段实现验收。
