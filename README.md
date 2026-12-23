# Tianshu

<p align="center">
  <strong>面向生产环境的 Go API + React 管理控制台全栈单体模板</strong>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27+" />
  <img src="https://img.shields.io/badge/React-19-61DAFB?style=flat-square&logo=react&logoColor=black" alt="React 19" />
  <img src="https://img.shields.io/badge/TypeScript-6.0-3178C6?style=flat-square&logo=typescript&logoColor=white" alt="TypeScript" />
  <img src="https://img.shields.io/badge/PostgreSQL-17-4169E1?style=flat-square&logo=postgresql&logoColor=white" alt="PostgreSQL 17" />
  <img src="https://img.shields.io/badge/Tailwind_CSS-v4-06B6D4?style=flat-square&logo=tailwindcss&logoColor=white" alt="Tailwind CSS v4" />
  <img src="https://img.shields.io/badge/MCP-Streamable_HTTP-10B981?style=flat-square" alt="MCP Streamable HTTP" />
  <img src="https://img.shields.io/badge/Docker-Single_Binary-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker Single Binary" />
</p>

Tianshu 采用 **「垂直业务切片 + 独立 sqlc + 嵌入 goose 迁移 + 单二进制嵌入式 SPA」** 架构：后端以显式装配替代黑盒魔法依赖注入，前端基于 Vite + TanStack + shadcn/ui 风格组件；构建时将前端产物嵌入单个 Go 二进制文件交付，并支持纯环境变量驱动的容器化生产部署。

- 🎯 **后端入口**：`server/cmd/server`（支持 `-config`、`-env-file`、`-migrate-only`）
- 🖥️ **前端入口**：`web/`（开发期由 Vite 代理 `/api`，生产期由 Go 单二进制内嵌的 `web/dist` 提供）
- 📖 **工程规范**：[`.trellis/spec/index.md`](.trellis/spec/index.md) · **🤖 AI 协作约定**：[`AGENTS.md`](AGENTS.md)

---

## ✨ 核心特性

- 🛡️ **开箱即用的 RBAC 与系统管理**：内置用户管理、角色管理、菜单/按钮/API 三级权限树、动态路由导航装配与组件/接口双重权限守卫。
- 🔐 **双 Token 安全认证闭环**：内存态短生命周期 Access JWT + `HttpOnly; SameSite=Lax` Refresh Token（`FOR UPDATE` 轮换、重放家族吊销、并发宽限期 `AUTH_REFRESH_STALE`）+ 前端 Single-Flight 跨标签页刷新锁与 Origin CSRF 防护。
- 🤖 **个人 API Key 与 MCP 协议端点**：支持签发带作用域（`scopes`）与过期时间的 `sk_` 密钥（SHA-256 哈希存储）；内置无状态 Streamable HTTP `/mcp` 端点，按 `API Key Scope ∩ RBAC 权限` 暴露只读系统 Tool。
- 📋 **异步审计日志与自动脱敏**：无阻塞采集后台写操作与认证登录事件，自动脱敏请求体敏感字段（`[REDACTED]`），队列饱和时切换有界同步兜底写入；业务处理崩溃在响应前恢复时仍记录 500。审计与通知保留清理启动即执行，之后按日调度。
- 📈 **可观测性与多副本扩展**：内置 Prometheus `GET /metrics`（HTTP 延迟/状态/路由、429、审计兜底与失败、SSE 订阅数、River 队列深度，可选 Bearer Token 保护）；`server.rate_limit_backend=postgres` 共享限流桶、PostgreSQL 共享登录失败锁定与 RBAC 版本失效 + `storage.driver=s3`（S3 兼容对象存储，手写 SigV4 无 SDK）支撑多副本部署。
- 🎛️ **双轨配置与动态安全策略**：`koanf/v2`（默认值 → YAML → `TIANSHU_*`）承载启动期基础设施与密钥并 fail-fast 校验；`sysconfig` 管理动态运行参数、枚举字典及结构化「安全与运行策略」面板（密码长度/复杂度、连续登录失败锁定、注册/OAuth 邮箱域名白名单、上传与头像上限、导出/任务产物 TTL、审计与通知保留期），内置范围与跨字段校验、敏感键禁公开与审计脱敏。
- 🌐 **全链路双语与浏览器时区**：前后端 `en-US` / `zh-CN` 字典 100% 键对称（CI 强校验）；后端统一存储 UTC `TIMESTAMPTZ`，前端通过 `Intl` 自动按浏览器时区与当前语言格式化。
- 🚦 **全套工程门禁与单二进制交付**：`sqlc diff`、`golangci-lint`（含 `depguard` 依赖边界守卫）、`govulncheck`、真实 PG 17 集成测试、Vitest 浏览器模式（Playwright Chromium）与多阶段 Docker 镜像一站齐备。

---

## 🏗️ 系统架构

### 全栈请求链路与模块边界

```mermaid
flowchart TB
    subgraph Clients["客户端"]
        SPA["React 19 SPA<br/>内存 Access JWT · Single-Flight 刷新锁"]
        Agent["AI Agent / MCP Client<br/>Bearer JWT 或 sk_ API Key"]
    end

    subgraph Edge["chi/v5 全局中间件链 (internal/app)"]
        MW["RequestID → Locale → AccessLog → Recover → CORS"]
    end

    subgraph Probes["探针 · 指标与静态资源 (不限流)"]
        Health["GET /healthz · GET /readyz"]
        Metrics["GET /metrics (Prometheus 文本)"]
        WebEmbed["embed_prod: web/dist SPA"]
    end

    subgraph API["/api/v1 业务接口"]
        APIRate["RateLimiter → AuditLog Middleware"]
        ModAuth["auth (登录 / 刷新 / 初始化)"]
        ModUser["user · role · permission"]
        ModAudit["auditlog · apikey"]
    end

    subgraph MCP["/mcp 协议适配器"]
        MCPRate["RateLimiter → AuthenticateMCP"]
        MCPServer["Stateless Streamable HTTP<br/>list_users · list_roles · list_audit_logs"]
    end

    subgraph Platform["平台基础设施 (internal/platform — 禁引 modules)"]
        Plat["apperr · config · database · httpx · i18n · logger · metrics · middleware · security · ssebroker · storage"]
    end

    subgraph Data["持久化与后台 Workers"]
        PG[("PostgreSQL 17<br/>pgx/v5 · per-module sqlc · goose")]
        Workers["Auth Cleanup Worker<br/>AuditLog Async Recorder & 90d Purge"]
    end

    SPA -->|"REST + Cookie"| MW
    Agent -->|"Streamable HTTP"| MW
    MW --> Health
    MW --> Metrics
    MW --> WebEmbed
    MW --> APIRate
    MW --> MCPRate
    APIRate --> ModAuth
    APIRate --> ModUser
    APIRate --> ModAudit
    MCPRate --> MCPServer
    MCPServer -.->|"窄接口 + Scope ∩ RBAC"| ModUser
    MCPServer -.->|"窄接口 + Scope ∩ RBAC"| ModAudit
    ModAuth --> Plat
    ModUser --> Plat
    ModAudit --> Plat
    ModAuth --> PG
    ModUser --> PG
    ModAudit --> PG
    Workers --> PG
```

### 双 Token 并发刷新与轮换机制

```mermaid
sequenceDiagram
    autonumber
    participant UI as React SPA (多并发请求 / 多标签页)
    participant Lock as api-client (Web Locks + BroadcastChannel)
    participant Auth as /api/v1/auth/refresh
    participant DB as PostgreSQL (refresh_tokens)

    UI->>Lock: 并发请求收到 401
    Lock->>Lock: 抢占刷新锁，仅放行 1 次刷新请求
    Lock->>Auth: POST /auth/refresh (携带 HttpOnly Refresh Cookie)
    Auth->>DB: SELECT ... FOR UPDATE 检查 token_hash
    alt 正常轮换
        Auth->>DB: 吊销旧 Token，写入同家族新 Token
        Auth-->>Lock: 200 OK (新 Access JWT + Set-Cookie)
        Lock-->>UI: 广播新会话并重放原请求
    else 并发宽限期内重放旧 Cookie
        Auth-->>Lock: 401 AUTH_REFRESH_STALE (不清除 Cookie)
        Lock->>Lock: 退避重试或采用其他标签页广播的新 Token
    else 非法重放已吊销 Token
        Auth->>DB: 吊销整个 Token Family
        Auth-->>Lock: 401 AUTH_REFRESH_REUSED
        Lock-->>UI: 清空内存状态并跳转 /sign-in
    end
```

---

## 🧩 内置模块与端点

| 模块 | 后端前缀 / 端点 | 前端路径 | 核心能力 |
| :--- | :--- | :--- | :--- |
| 🔑 `auth` | `/api/v1/auth/*` | `/setup` · `/sign-in` · `/sign-up` · `/settings` · `/settings/sessions` | 首次系统初始化、登录/注册/登出、Refresh 轮换、个人资料、修改密码与活跃会话管理 |
| 👥 `user` | `/api/v1/users/*` | `/system/users` | 用户分页检索、状态筛选与服务端排序（含多角色展示）、批量启停/强制下线/删除、创建/编辑/禁用（联动吊销会话与 Key）、重置密码、分配角色，并禁止对当前登录账号执行禁用/删除/重置密码/分配角色等自锁操作 |
| 🎭 `role` | `/api/v1/roles/*` | `/system/roles` | 角色 CRUD、系统内置角色保护、权限树批量授权 |
| 🌳 `permission` | `/api/v1/permissions/*` | `/system/permissions` | 菜单/按钮/API 权限树形结构维护 |
| 📜 `auditlog` | `/api/v1/audit-logs/*` | `/system/audit-logs` | 操作日志与登录日志多维检索、脱敏请求体 JSON 预览与异步导出 |
| 🎛️ `sysconfig` | `/api/v1/configs/*` · `/api/v1/dicts/*` | `/system/configs` · `/system/dicts` | 动态运行参数、结构化「安全与运行策略」面板、登录/OAuth 开关、数据字典维护与 `/configs/public` 缓存接口 |
| 🗝️ `apikey` | `/api/v1/api-keys/*` | `/settings/api-keys` | 个人 `sk_` API Key 签发、作用域限制、过期设置与吊销 |
| 🤖 `mcp` | `POST /mcp` | — | 无状态 Streamable HTTP MCP 服务（内置 `list_users`、`list_roles`、`list_audit_logs` 只读 Tool） |
| 💓 探针 | `/healthz` · `/readyz` | — | 进程存活探针与 PostgreSQL 连通性就绪检查（不计入 API 限流） |
| 📈 指标 | `/metrics` | — | Prometheus 文本指标（`metrics_token` 非空时需 Bearer Token；不计入 API 限流与审计） |

> 💡 **MCP 鉴权说明**：客户端调用 `POST /mcp` 时通过 `Authorization: Bearer <token>` 传入个人 API Key（`sk_...`）或 Access JWT；工具执行时同时校验 `API Key Scope` 与用户当前有效 RBAC 权限，并在错误返回前经 `sanitizeToolError` 脱敏。

---

## 📁 目录结构

```text
Tianshu/
├── server/
│   ├── cmd/server/              # 进程入口：加载配置、执行迁移或启动 HTTP 服务
│   ├── configs/                 # 开发用 config.yaml（生产镜像不复制）
│   ├── internal/
│   │   ├── app/                 # 显式装配：中间件链、模块路由、Workers、集成测试
│   │   ├── platform/            # 基础设施：apperr / config / database / httpx / i18n / logger / middleware / security
│   │   └── modules/             # 垂直切片：auth / user / role / permission / auditlog / apikey / mcp
│   └── migrations/              # goose 嵌入迁移（数据库 schema 唯一真源）
├── web/
│   ├── src/
│   │   ├── features/            # 业务特性切片：auth / system / settings / dashboard / errors
│   │   ├── routes/              # TanStack Router 文件路由（含 _authenticated 守卫）
│   │   ├── components/          # shadcn/ui 透明组件与通用 DataTable / Layout / Guard
│   │   ├── lib/                 # api-client（Single-Flight 401 锁）、query-client、datetime
│   │   └── i18n/                # 公共中英字典与 feature 字典自动聚合
│   ├── scripts/check-i18n.mjs   # 前后端 i18n 键对称强校验脚本
│   ├── embed_prod.go            # -tags embed_web 生产嵌入产物（web/dist）
│   └── embed_stub.go            # 默认开发桩（不嵌入静态资源）
├── scripts/                     # init.sh / postgres 初始化脚本
├── .githooks/                   # pre-commit / commit-msg 本地钩子
├── .github/workflows/ci.yml     # 统一 CI：门禁、PG 集成测试、漏洞扫描、单二进制与容器构建
├── Makefile                     # 本地开发 / 测试 / 构建统一入口
├── Dockerfile / docker-compose.yml
├── .air.toml                    # make dev 的 Go 热重载配置
└── .trellis/spec/               # 架构、后端、前端、工程、工作流规范
```

---

## 🛠️ 技术栈与前置条件

### 技术选型

| 层 | 选型 |
| :--- | :--- |
| ⚙️ 后端 | Go 1.27+、`chi/v5`、`koanf/v2`、`pgx/v5`、`sqlc` v1.31.1（按模块生成到 `internal/<domain>db`）、`goose/v3` 嵌入迁移、`slog`、`golang-jwt/v5`、`argon2id`、`modelcontextprotocol/go-sdk` |
| 🎨 前端 | React 19、Vite、TypeScript、TanStack Router / Query / Table、React Hook Form + Zod、Tailwind CSS v4、shadcn/ui 风格组件、i18next、Zustand |
| 🧪 测试与门禁 | Go `-race` 单测与 PostgreSQL 集成测试、`golangci-lint` v2.15.0、`govulncheck` v1.11.0、Vitest 浏览器模式（Playwright Chromium）、ESLint、Prettier、i18n 键对称校验 |
| 🐳 运行环境 | PostgreSQL 17、Node.js 24+、pnpm 12.23.0（见 `web/package.json` 的 `packageManager`）、Docker 多阶段构建 |

### 环境准备

- **Go 1.27+**（以 `go.mod` 为准；CI 使用 `go-version-file: go.mod`）
- **Node.js 24+** 与 **pnpm 12.23.0**（可执行 `corepack enable` 自动切换）
- **PostgreSQL 17**：推荐运行 `make db-up` 启动 `docker-compose.yml` 中的 PG 17（自动创建开发库与 `tianshu_test` 测试库）；也可自备 PostgreSQL 并通过 DSN 覆盖
- **Playwright Chromium**（前端 Vitest 浏览器模式前置，首次或依赖更新后执行一次）：

  ```bash
  make test-browser-install
  ```

- **可选工具**：`air`（`make dev` 检测到即启用 Go 热重载，未安装则回退 `go run`）、`govulncheck`（`make vuln` 必需：`go install golang.org/x/vuln/cmd/govulncheck@v1.11.0`）

---

## 🚀 快速开始

```bash
# 1. 启用仓库 Git hooks（pre-commit 增量检查 + Conventional Commits 校验）
make hooks

# 2. 安装前端依赖
pnpm --dir web install

# 3. 启动本地 PostgreSQL 17（开发库 + tianshu_test，需要本机 Docker）
make db-up

# 4. 执行嵌入迁移（读取根目录 .env 与 server/configs/config.yaml）
make migrate-up

# 5. 并行启动 Go 后端（air 或 go run）与 Vite 前端
make dev
```

启动后访问前端 <http://localhost:5173>（首次启动系统未初始化时会自动引导至 `/setup` 创建初始超级管理员；初始化标记只增不减，若所有超级管理员都被移除，公开 Setup 不会重开，需由运维恢复访问）；后端健康检查位于 <http://127.0.0.1:8080/healthz>。

> ⚠️ **注意**：`make dev` **不会**自动启动数据库或执行迁移，请先确保已执行 `make db-up && make migrate-up`。若尚未生成根目录 `.env`，可执行 `make init` 或手动配置 `TIANSHU_DATABASE__DSN` 与 `TIANSHU_AUTH__JWT_SECRET`。

### 🪄 基于模板初始化新项目

使用 `scripts/init.sh` 一键同步新项目标识、Go module 路径、环境变量前缀、数据库名、Docker/CI 配置，并向根目录 `.env` 写入随机生成的开发 JWT secret（已 gitignore，合并更新不覆盖其它变量；`server/configs/config.yaml` 保持开发占位不写入真实密钥）：

```bash
make init NAME=acme-console MODULE=github.com/acme/console TITLE="Acme Console"
```

> 该脚本不会自动重置 Git 历史，如需全新仓库请手动处理 `.git`。

---

## ⚡ 常用命令

| 命令 | 说明 |
| :--- | :--- |
| `make help` | 列出所有可用目标 |
| `make hooks` | 设置 `core.hooksPath=.githooks` 与 `commit.template=.gitmessage` |
| `make init NAME=... MODULE=... [TITLE=...]` | 初始化新项目名称、Go module、环境变量前缀、数据库名与本地 `.env` |
| `make db-up` / `make db-down` | 启动 / 停止本地 PostgreSQL 17 容器（自动确保 `tianshu_test` 存在） |
| `make migrate-up` | 以 `-migrate-only` 执行嵌入的 goose 迁移 |
| `make dev` / `make dev-server` | 并行启动前后端（支持 `air` 热重载） / 仅启动 Go 后端 |
| `make sqlc` / `make sqlc-verify` | 重新生成各模块 `sqlc` 查询 / 执行 `sqlc vet` 与 `sqlc diff` 漂移校验 |
| `make fmt` / `make lint` | `golangci-lint fmt` 格式化 / `golangci-lint run` 静态检查与 `depguard` 边界校验 |
| `make test-unit` | 纯 Go 单元测试（`-race -count=1`，无外部依赖） |
| `make test-int` | 真实 PostgreSQL 集成测试（`-tags=integration`，读取 `TEST_DATABASE_URL`） |
| `make test-browser-install` | 安装 Playwright Chromium（Vitest 浏览器模式前置） |
| `make check` | 全量门禁：`sqlc-verify` + `lint` + `test-unit` + 前端 `check`（`tsc`、ESLint、Prettier、`i18n:check`、Vitest） |
| `make vuln` | `govulncheck ./...` 扫描 Go 依赖已知漏洞 |
| `make build-server` / `make build` | 仅编译后端 / 构建前端产物并编译嵌入 SPA 的单二进制 `bin/tianshu`（`-tags embed_web`） |
| `make clean` | 清理 `bin/` 构建产物 |

---

## ⚙️ 环境变量与配置

配置加载顺序为 **默认值 → `server/configs/config.yaml`（若存在）→ 环境变量**；启动时还会尝试加载当前目录 `.env`（可通过 `-env-file` 指定路径；已导出的 OS 环境变量优先，文件不存在则静默忽略）。

- **前缀与层级映射**：前缀为 `TIANSHU_`，嵌套键以双下划线 `__` 分隔并转小写（例如 `TIANSHU_DATABASE__DSN` → `database.dsn`）。
- **配置文件行为**：默认 `-config server/configs/config.yaml` 不存在时会被静默忽略，直接回退为“默认值 + 环境变量”（生产容器即采用此模式）。
- **列表型配置**：`server.trusted_proxies`、`server.cors_allowed_origins`、`server.csrf_allowed_origins` 在环境变量中支持有限，建议通过 YAML 挂载配置。

| 环境变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `TIANSHU_APP__ENV` | `development` | 运行环境：`development` / `test` / `production` |
| `TIANSHU_SERVER__HOST` | `127.0.0.1` | 监听地址（容器镜像内默认 `0.0.0.0`） |
| `TIANSHU_SERVER__PORT` | `8080` | 监听端口 |
| `TIANSHU_DATABASE__DSN` | 无（config 示例为本地 dev DSN） | PostgreSQL DSN，**生产必需** |
| `TIANSHU_DATABASE__AUTO_MIGRATE` | `false` | 启动时自动迁移；**生产必须为 `false`** |
| `TIANSHU_AUTH__JWT_SECRET` | 无（config 示例为 dev 占位） | JWT 签名密钥（≥ 32 字节）；**生产必需**且拒绝开发默认值 |
| `TIANSHU_AUTH__COOKIE_SECURE` | `true` | Refresh Cookie 是否仅走 HTTPS；**生产必须为 `true`** |
| `TIANSHU_AUTH__JWT_ISSUER` | `tianshu` | JWT `iss` 签发者标识 |
| `TIANSHU_SERVER__RATE_LIMIT_RPS` / `BURST` | `20` / `40` | `/api/v1` 与 `/mcp` 限流速率与突发容量 |
| `TIANSHU_SERVER__RATE_LIMIT_BACKEND` | `memory` | 限流后端：`memory`（单节点进程内）/ `postgres`（多副本共享桶，fail-open） |
| `TIANSHU_SERVER__METRICS_ENABLED` / `METRICS_TOKEN` | `true` / 空 | 是否挂载 `/metrics`；token 非空时要求 `Authorization: Bearer <token>` |
| `TIANSHU_STORAGE__DRIVER` | `local` | 对象存储驱动：`local`（`local_dir`）/ `s3`（多副本共享，需配置 `storage.s3.*`） |
| `TIANSHU_STORAGE__S3__ENDPOINT` / `BUCKET` / `ACCESS_KEY_ID` / `SECRET_ACCESS_KEY` | 空 | S3 兼容存储连接与凭据（`driver=s3` 时启动期必填；生产环境 endpoint 必须使用 HTTPS） |
| `TIANSHU_LOG__LEVEL` / `FORMAT` | `info` / `json` | 日志级别（`debug`/`info`/`warn`/`error`）与格式（`text`/`json`） |

---

## 🐳 生产部署（Docker）

`Dockerfile` 采用多阶段构建（`node:24-alpine` 构建前端 → `golang:1.27-alpine` 编译 `-tags embed_web` 静态单二进制 → `alpine:3.21` 运行），以非 root 用户 `tianshu` 运行，内置 `HEALTHCHECK` 探测 `/healthz`。默认文件和任务产物分别保存在 `/app/data/storage` 与 `/app/data/task-artifacts`；使用本地驱动时，挂载持久卷以在替换容器后保留文件。若改用宿主机目录挂载，目录必须允许容器用户写入。

```bash
docker build -t tianshu:latest .
```

运行镜像**不包含** `server/configs/config.yaml`，内置 `TIANSHU_APP__ENV=production`、`TIANSHU_SERVER__HOST=0.0.0.0`、`TIANSHU_SERVER__PORT=8080`、`TIANSHU_AUTH__COOKIE_SECURE=true`。生产启动校验会拒绝 `auto_migrate=true`、`cookie_secure=false` 或开发默认 `jwt_secret`，因此**迁移必须在启动服务前独立执行**（`-migrate-only` 同样遵守生产校验）。升级时也先执行迁移；权限缓存与管理员凭据撤销依赖 `00008`。

```dotenv
# .env.production 示例
TIANSHU_APP__ENV=production
TIANSHU_DATABASE__DSN=postgres://tianshu:<password>@db:5432/tianshu?sslmode=require
TIANSHU_AUTH__JWT_SECRET=<openssl rand -hex 24 生成的密钥>
TIANSHU_AUTH__COOKIE_SECURE=true
TIANSHU_DATABASE__AUTO_MIGRATE=false
```

```bash
# 1. 执行嵌入迁移（可幂等重复运行）
docker run --rm --env-file .env.production tianshu:latest -migrate-only

# 2. 启动单二进制服务，将默认本地存储和任务产物保存在命名卷中
docker run -d --name tianshu --env-file .env.production -p 8080:8080 \
  -v tianshu-data:/app/data tianshu:latest
```

### 🌐 反向代理与限流

应用默认**不信任任何转发头**：仅当请求来自 `server.trusted_proxies` 中列出的裸 IP 或 CIDR（如 `10.0.0.0/8`、`::1`；空字符串或非法值会在启动时报错）时，才会采用 `X-Forwarded-For` / `X-Real-IP` 解析客户端 IP。限流作用于 `/api/v1` 与 `/mcp`（探针与静态资源不限流），按解析后的客户端 IP 计数；若部署在反代后未配置 `trusted_proxies`，所有请求将共享反代节点的同一个限流桶。

生产需要同时配置可信代理与 CORS/CSRF 来源时，请挂载 YAML 并显式传入 `-config`：

```yaml
# config.prod.yaml
server:
  trusted_proxies:
    - 10.0.0.0/8
    - 172.16.0.0/12
  cors_allowed_origins:
    - https://console.example.com
  csrf_allowed_origins:
    - https://console.example.com
  rate_limit_rps: 20
  rate_limit_burst: 40
  # 多副本部署：所有副本共享 PostgreSQL 限流桶（默认 memory 仅适合单节点）
  rate_limit_backend: postgres
  metrics_enabled: true
  metrics_token: <可选：/metrics 的 Bearer Token>
storage:
  # 多副本部署：文件与任务产物共享 S3 兼容对象存储（默认 local 仅适合单节点或共享卷）
  driver: s3
  s3:
    endpoint: https://minio.internal:9000
    region: us-east-1
    bucket: tianshu
    access_key_id: <access key>
    secret_access_key: <secret key>
    path_style: true
    prefix: tianshu
```

```bash
docker run -d --name tianshu \
  --env-file .env.production \
  -v "$PWD/config.prod.yaml:/app/config.prod.yaml:ro" \
  -v tianshu-data:/app/data \
  -p 8080:8080 \
  tianshu:latest -config /app/config.prod.yaml
```

> 🔒 生产环境通常在反向代理层终止 TLS，请确保始终保持 `auth.cookie_secure=true` 并仅通过 HTTPS 对外暴露。多副本部署时 SSE 扇出已由 PostgreSQL `LISTEN/NOTIFY` 天然跨实例，只需额外启用 `rate_limit_backend=postgres` 与 `storage.driver=s3`；`/metrics` 建议配置 `metrics_token` 或仅在内网暴露。

---

## 🧪 测试、CI 与提交规范

- **CI 流水线（`.github/workflows/ci.yml`）**：在 `push main/master` 与 `pull_request` 触发，伴随 `postgres:17-alpine` 服务依次运行 `make check`、`make test-int`（默认 `TEST_DATABASE_URL=postgres://tianshu:tianshu@localhost:5432/tianshu_test?sslmode=disable`）、`make vuln`、`make build` 与 `docker build`，并以默认本地存储启动容器，检查 `/readyz`。
- **本地 Hooks（`make hooks`）**：
  - `.githooks/pre-commit`：存在 staged Go 文件时运行 `golangci-lint run --new-from-rev=HEAD ./...`（作用于 `HEAD` 起的工作区变更），存在 staged `web/src` 文件时运行前端 ESLint，同时提供小步提交行数守卫（建议 ≤ 400 行，超过 800 行默认拦截，可通过 `ALLOW_LARGE_COMMIT=1` 放行）。
  - `.githooks/commit-msg`：校验 Conventional Commits v1.0.0 标题格式、禁用末尾句号，以及 `feat`/`fix`/`refactor`/`perf`/破坏性提交的正文非空要求。

---

## 📜 契约摘要

- **HTTP 与错误模型**：直接返回标准 HTTP 状态码（`200`/`201`/`204`/`4xx`/`5xx`），无 `{ data, meta, request_id }` 包装；所有响应携带 `X-Request-ID`；错误响应统一为 `{ "code": "...", "message": "...", "details"?: [...] }`。
- **5 层错误处理**：`apperr` 领域错误 → `service` → `handler` → 中间件（统一 JSON、405/413、Recover/AccessLog、限流）→ 前端 `api-client` 错误码字典与本地化提示。
- **架构边界**：`server/internal/platform/` 禁止反向依赖 `server/internal/modules/*`（由 `.golangci.yml` 的 `depguard` 强制拦截）。
- **配置分层与动态策略**：`database.*`、`server.*` 拓扑/监听、`storage.driver`/`s3.*`、`auth.jwt_secret`/`cookie_secure` 等基础设施与密钥必须留在 YAML/环境变量并启动期 `Validate()`；运行期业务策略（密码策略、登录失败锁定、邮箱域名白名单、会话 TTL、上传上限、产物/导出 TTL、审计与通知保留天数）存入 `sys_configs` 并支持控制台热更新，读取失败或未配置时回退至 `config.Config` 默认值（注册与密码策略按 fail-closed 处理）。
- **运维与扩展**：`/metrics` 输出 Prometheus 文本且独立于 `/api/v1`；多副本必须启用 `rate_limit_backend=postgres` 与 `storage.driver=s3`。权限快照缓存最多 10,000 个条目、30s TTL，各次鉴权读取共享版本；RBAC 与用户状态变更在同一数据库事务内递增版本。登录失败计数也保存在 PostgreSQL 中供副本共享。

---

## 📚 文档索引

- 🗺️ 规范总索引：[`.trellis/spec/index.md`](.trellis/spec/index.md)
  - 🏛️ 架构设计：[`.trellis/spec/architecture/index.md`](.trellis/spec/architecture/index.md)
  - ⚙️ 后端规范：[`.trellis/spec/backend/index.md`](.trellis/spec/backend/index.md)
  - 🎨 前端规范：[`.trellis/spec/frontend/index.md`](.trellis/spec/frontend/index.md)
  - 🛠️ 工程与门禁：[`.trellis/spec/engineering/index.md`](.trellis/spec/engineering/index.md)
  - 🔍 代码评审与工作流：[`.trellis/spec/workflow/index.md`](.trellis/spec/workflow/index.md)
  - 🧠 记忆层指南：[`.trellis/spec/guides/index.md`](.trellis/spec/guides/index.md)
- 🤖 AI 协作约定：[`AGENTS.md`](AGENTS.md)
