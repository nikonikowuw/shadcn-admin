# Tianshu

Tianshu 是一个「Go API + React 管理控制台」的全栈单体模板：后端按业务垂直切片组织、独立 `sqlc` 生成类型化查询、嵌入 `goose` 迁移；前端基于 Vite + TanStack + shadcn/ui 风格组件；构建时把前端产物嵌入单个 Go 二进制交付，同时支持纯环境变量驱动的容器化生产部署。

- **后端入口**：`server/cmd/server`（`-config`、`-env-file`、`-migrate-only`）
- **前端入口**：`web/`（开发期 Vite 代理 `/api`，生产期由单二进制内嵌的 `web/dist` 提供）
- **示例模块**：`item`（`make clean-example` 可一键剥离，保留 `auth`、平台层与 UI 骨架）
- **规范索引**：[`.trellis/spec/index.md`](.trellis/spec/index.md)

## 目录结构

```text
Tianshu/
├── server/
│   ├── cmd/server/              # 进程入口：加载配置、执行迁移或启动 HTTP 服务
│   ├── configs/                 # 开发用 config.yaml 与 .env.example（生产镜像不复制）
│   ├── internal/
│   │   ├── app/                 # 应用装配、中间件链、路由与集成测试
│   │   ├── platform/            # apperr / config / database / httpx / i18n / logger / middleware / security
│   │   └── modules/             # 垂直切片：auth（示例：item），各自持有 sqlc 查询与 locales
│   └── migrations/              # goose 嵌入迁移，数据库 schema 唯一来源
├── web/                         # React SPA：features/<domain>、routes、lib、i18n、embed_*.go
├── scripts/                     # init.sh / clean-example.sh / postgres 初始化脚本
├── .githooks/                   # pre-commit / commit-msg
├── .github/workflows/ci.yml     # 统一 CI（质量门禁、集成测试、漏洞扫描、构建、镜像）
├── Makefile                     # 本地开发/测试/构建统一入口
├── Dockerfile / docker-compose.yml
├── .air.toml                    # make dev 的 Go 热重载配置
└── .trellis/spec/               # 架构、后端、前端、工程、工作流规范
```

## 技术栈

| 层 | 选型 |
| :--- | :--- |
| 后端 | Go 1.27+、`chi/v5`、`koanf/v2`、`pgx/v5`、`sqlc` v1.31.1（按模块生成到 `internal/<domain>db`）、`goose/v3` 嵌入迁移、`slog`、`golang-jwt/v5`、`argon2id` |
| 前端 | React 19、Vite、TypeScript、TanStack Router / Query / Table、Tailwind CSS v4、shadcn/ui 风格组件、i18next、Zustand |
| 测试与门禁 | Go `-race` 单测与 PostgreSQL 集成测试、`golangci-lint` v2.15.0、`govulncheck`、Vitest 浏览器模式（Playwright Chromium）、ESLint、Prettier、i18n 键对称校验 |
| 运行环境 | PostgreSQL 17、Node 24、pnpm 12.23.0（见 `web/package.json` 的 `packageManager`）、Docker 多阶段构建 |

## 前置条件

- **Go 1.27+**（版本以 `go.mod` 为准；CI 使用 `go-version-file: go.mod`）
- **Node.js 24+** 与 **pnpm**（仓库锁定 `pnpm@12.23.0`，可执行 `corepack enable` 自动切换）
- **PostgreSQL 17**：推荐本机 Docker（`make db-up` 启动 `docker-compose.yml` 中的 PG 17，自动创建开发库与 `tianshu_test` 测试库）；也可自备 PostgreSQL 并通过环境变量/配置覆盖 DSN
- **Playwright Chromium**（前端 Vitest 运行在浏览器模式，首次或依赖更新后执行一次）：

  ```bash
  make test-browser-install
  # 等价于：pnpm --dir web run test:browser:install
  ```

- 可选：`air`（`make dev` 检测到即启用 Go 热重载，未安装则回退 `go run`）、`govulncheck`（`make vuln` 必需：`go install golang.org/x/vuln/cmd/govulncheck@v1.11.0`）

## 快速开始

```bash
# 1. 启用仓库 Git hooks（pre-commit 轻量检查 + Conventional Commits 校验）
make hooks

# 2. 安装前端依赖
pnpm --dir web install

# 3. 启动本地 PostgreSQL 17（开发库 + tianshu_test，需要本机 Docker）
make db-up

# 4. 执行嵌入迁移（读取根目录 .env 与 server/configs/config.yaml）
make migrate-up

# 5. 并行启动后端（air 或 go run）与 Vite 前端
make dev
```

启动后访问前端 <http://localhost:5173>（Vite 代理 API），后端健康检查 <http://127.0.0.1:8080/healthz>。

> **注意**：`make dev` **不会**自动启动数据库或执行迁移，请先确保已执行 `make db-up && make migrate-up`。
> 若使用 `make dev` 仍未生成根目录 `.env`，可先执行 `make init NAME=... MODULE=...` 或手动设置 `TIANSHU_DATABASE__DSN` / `TIANSHU_AUTH__JWT_SECRET`。

基于模板初始化新项目（生成自定义 `.env` 密钥、同步模块名/环境变量前缀/数据库名/CI 配置）：

```bash
make init NAME=acme-console MODULE=github.com/acme/console TITLE="Acme Console"
```

`scripts/init.sh` 会把生成的 JWT secret 写入**根目录 `.env`**（已 gitignore，合并更新不覆盖其它变量），`server/configs/config.yaml` 保持开发占位不写入真实密钥；并不会自动重置 Git 历史，如需全新仓库请手动处理 `.git`。

## 常用命令

| 命令 | 说明 |
| :--- | :--- |
| `make help` | 列出所有可用目标 |
| `make hooks` | 设置 `core.hooksPath=.githooks`，启用 `pre-commit` 与 `commit-msg` |
| `make init NAME=... MODULE=... [TITLE=...]` | 初始化新项目标识、环境变量前缀、数据库名、CI/Docker 配置与本地 `.env` |
| `make clean-example` | 剥离示例 `item` 模块（后端/迁移/前端/路由/i18n）并校验无残留 |
| `make db-up` | 启动本地 PostgreSQL 17 容器并确保 `tianshu_test` 存在 |
| `make db-down` | 停止本地 PostgreSQL 容器 |
| `make migrate-up` | 以 `-migrate-only` 运行嵌入的 goose 迁移 |
| `make dev` | 并行启动 Go 后端（有 `air` 则热重载）与 Vite 前端；先执行 `make db-up && make migrate-up` |
| `make dev-server` | 仅启动 Go 后端 |
| `make test-unit` | 纯 Go 单元测试（`-race -count=1`，无外部依赖） |
| `make test-int` | 真实 PostgreSQL 集成测试（`-tags=integration`，读取 `TEST_DATABASE_URL`） |
| `make test-browser-install` | 安装 Playwright Chromium（Vitest 浏览器模式前置） |
| `make check` | 全量质量门禁：`sqlc-verify` + `lint` + `test-unit` + 前端 `check` |
| `make sqlc` | 重新生成各模块 `sqlc` 类型化查询 |
| `make sqlc-verify` | `sqlc vet` 校验查询 + `sqlc diff` 校验生成物是否漂移 |
| `make fmt` / `make lint` | `golangci-lint fmt` 格式化 / `golangci-lint run` 静态检查 |
| `make vuln` | `govulncheck ./...` 扫描 Go 依赖漏洞；未安装工具时直接失败并提示安装命令 |
| `make build-server` | 仅编译 Go 后端二进制（不嵌入前端） |
| `make build` | 构建前端产物并编译嵌入 SPA 的单二进制 `bin/tianshu` |
| `make clean` | 删除 `bin/` 构建产物 |

`make check` 会依次运行 `sqlc-verify`、`lint`、`test-unit` 与 `pnpm --dir web run check`（`typecheck`、ESLint、Prettier `format:check`、`i18n:check`、Vitest 浏览器模式）。运行前请确认已执行 `make test-browser-install`。

## 环境变量与配置

配置加载顺序为 **默认值 → `server/configs/config.yaml`（若存在）→ 环境变量**，启动时还会尝试加载当前目录的 `.env`（`-env-file` 可改路径；已导出的 OS 环境变量优先，不存在则静默跳过）。

- 环境变量前缀：`TIANSHU_`
- 嵌套键用双下划线 `__` 分隔，键名转小写：`TIANSHU_DATABASE__DSN` → `database.dsn`，`TIANSHU_SERVER__PORT` → `server.port`
- 默认配置文件路径 `server/configs/config.yaml`：**文件不存在会被静默忽略**，仅使用默认值 + 环境变量（生产容器即如此）
- 列类型的配置项（如 `server.trusted_proxies`、`server.cors_allowed_origins`、`server.csrf_allowed_origins`）在环境变量中支持有限，建议通过 YAML 配置

| 环境变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `TIANSHU_APP__ENV` | `development` | 运行环境：`development` / `test` / `production` |
| `TIANSHU_SERVER__HOST` | `127.0.0.1` | 监听地址；容器镜像内默认为 `0.0.0.0` |
| `TIANSHU_SERVER__PORT` | `8080` | 监听端口；容器镜像内默认 `8080` |
| `TIANSHU_DATABASE__DSN` | 无（配置示例为本地 dev DSN） | PostgreSQL DSN，**生产必需** |
| `TIANSHU_DATABASE__AUTO_MIGRATE` | `false` | 启动时自动迁移；**生产必须为 `false`** |
| `TIANSHU_AUTH__JWT_SECRET` | 无（配置示例为 dev 占位） | JWT 签名密钥，至少 32 字节；**生产必需**且拒绝开发默认值 |
| `TIANSHU_AUTH__COOKIE_SECURE` | `true` | Refresh Cookie 是否仅走 HTTPS；**生产必须为 `true`** |
| `TIANSHU_AUTH__JWT_ISSUER` | `tianshu` | JWT `iss` |
| `TIANSHU_SERVER__RATE_LIMIT_RPS` / `TIANSHU_SERVER__RATE_LIMIT_BURST` | `20` / `40` | API 限流速率与突发容量 |
| `TIANSHU_LOG__LEVEL` / `TIANSHU_LOG__FORMAT` | `info` / `json` | 日志级别（`debug`/`info`/`warn`/`error`）与格式（`text`/`json`） |

> 本地开发推荐的密钥注入方式：`make init` 写入根目录 `.env`；`.env` 已被 gitignore，切勿提交真实密钥。

## 生产部署（Docker）

镜像为多阶段构建：`node:24-alpine` 构建前端 → `golang:1.27-alpine` 编译带 `-tags embed_web` 的静态单二进制 → `alpine` 运行镜像，非 root 用户 `tianshu`，内置 `HEALTHCHECK` 探测 `/healthz`。

```bash
docker build -t tianshu:latest .
```

运行镜像**不包含** `server/configs/config.yaml`，完全由环境变量驱动（进程默认的 `-config server/configs/config.yaml` 在镜像内不存在，会被静默忽略）：

- 镜像内置：`TIANSHU_APP__ENV=production`、`TIANSHU_SERVER__HOST=0.0.0.0`、`TIANSHU_SERVER__PORT=8080`、`TIANSHU_AUTH__COOKIE_SECURE=true`
- 必须由运行时提供：`TIANSHU_DATABASE__DSN`、`TIANSHU_AUTH__JWT_SECRET`（至少 32 字节的随机值，例如 `openssl rand -hex 24`）

`.env.production` 示例：

```dotenv
TIANSHU_APP__ENV=production
TIANSHU_DATABASE__DSN=postgres://tianshu:<password>@db:5432/tianshu?sslmode=require
TIANSHU_AUTH__JWT_SECRET=<openssl rand -hex 24 生成的密钥>
TIANSHU_AUTH__COOKIE_SECURE=true
TIANSHU_DATABASE__AUTO_MIGRATE=false
```

**迁移必须在启动前单独执行**（生产环境禁止 `auto_migrate=true`，启动校验会拒绝启动；`-migrate-only` 读取同一套环境变量，同样要满足生产校验）：

```bash
# 1. 应用嵌入迁移（读取同一份环境变量；可重复执行）
docker run --rm --env-file .env.production tianshu:latest -migrate-only

# 2. 启动服务
docker run -d --name tianshu --env-file .env.production -p 8080:8080 tianshu:latest
```

生产启动校验会强制：`app.env=production` 时 `auth.cookie_secure=true`、`database.auto_migrate=false`、`auth.jwt_secret` 不得为开发默认值。`/healthz`（进程存活）与 `/readyz`（含 PostgreSQL 连通性）可用于负载均衡与编排探活。

### 反向代理与限流

应用默认不信任任何转发头：只有来自 `server.trusted_proxies` 中所列 IP/CIDR 的请求，才会采用 `X-Forwarded-For`（或 `X-Real-IP`）解析真实客户端 IP；限流仅作用于 `/api/v1`（探针与静态资源不受限），按解析后的客户端 IP 计数，未配置时以 TCP 对端地址为准（放在反代后会导致所有请求共享同一 IP 桶）。生产环境若需同时覆盖 CORS/CSRF 来源与可信代理，请挂载 YAML 并显式传入 `-config`（注意路径不存在会被静默忽略，务必确认挂载成功）：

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
```

```bash
docker run -d --name tianshu \
  --env-file .env.production \
  -v "$PWD/config.prod.yaml:/app/config.prod.yaml:ro" \
  -p 8080:8080 \
  tianshu:latest -config /app/config.prod.yaml
```

`trusted_proxies` 仅接受裸 IP 或 CIDR（如 `10.0.0.0/8`、`::1`），空字符串或非法值会在启动时失败。HTTPS 通常在反向代理终止，因此生产必须保持 `auth.cookie_secure=true` 且仅通过 HTTPS 暴露。

## 测试与 CI

| 门禁 | 内容 |
| :--- | :--- |
| `make test-unit` | Go 单元测试（`-race -count=1`），不依赖数据库 |
| `make test-int` | 真实 PostgreSQL 集成测试，`TEST_DATABASE_URL` 默认 `postgres://tianshu:tianshu@localhost:5432/tianshu_test?sslmode=disable`，可通过同名变量覆盖 |
| `make check` | `sqlc vet` + `sqlc diff`、`golangci-lint run`、Go 单测、前端全量检查（含 Vitest 浏览器模式） |
| `make vuln` | `govulncheck ./...`；工具不存在时失败并给出安装命令 |
| `make build` | 前端构建 + `-tags embed_web` 单二进制构建 |

CI（`.github/workflows/ci.yml`）在 `push main/master` 与 `pull_request` 触发，提供 `postgres:17-alpine` 服务（库 `tianshu_test`，用户/密码 `tianshu`），依次执行：`make check`、`make test-int`、`make vuln`（`govulncheck` v1.11.0）、`make build`、`docker build -t tianshu:ci .`。CI 固定 `sqlc` v1.31.1、`golangci-lint` v2.15.0、Playwright Chromium 与 Node 24 / pnpm 12.23.0。

本地提交前：`make hooks` 启用 `.githooks/pre-commit`（存在 staged Go 文件时运行 `golangci-lint run --new-from-rev=HEAD ./...`，注意其范围是从 `HEAD` 起的工作区改动而非仅 staged 行；存在 staged `web/src` 文件时运行前端 ESLint）与 `.githooks/commit-msg`（Conventional Commits 校验）。

## i18n 与错误契约摘要

- **HTTP 契约**：使用纯 HTTP 状态码（`200`/`201`/`204`/`4xx`/`5xx`），**没有** `{ data, meta, request_id }` 包装；每个响应携带 `X-Request-ID`；错误响应体固定为 `{ "code": "...", "message": "...", "details"?: [...] }`。
- **错误处理 5 层链路**：`apperr` 领域错误 → service → handler → 中间件（统一 JSON、405/413 等协议错误、Recover/AccessLog、限流）→ 前端 `api-client` 错误码字典与本地化提示。
- **后端 i18n**：平台与各模块自带 `locales/`（`en-US.json` / `zh-CN.json`），按错误码翻译；`Accept-Language` 决定响应语言。
- **前端 i18n**：`web/src/i18n/locales/{en-US,zh-CN}.json` 与各 feature 的 locales 必须 100% 键对称，由 `pnpm --dir web run i18n:check` 强制校验。
- **认证契约**：Access JWT 仅存于浏览器内存（不落 `localStorage`）；Refresh Token 为 `HttpOnly; SameSite=Lax` Cookie，每次刷新轮换并在重放时吊销整族。并发刷新在宽限期内重放旧 Cookie 返回 `401 AUTH_REFRESH_STALE` 且不清除 Cookie，由前端 Single-Flight / 跨标签页锁重试。

## 文档索引

- 项目规范总索引：[`.trellis/spec/index.md`](.trellis/spec/index.md)
  - 架构：[`.trellis/spec/architecture/index.md`](.trellis/spec/architecture/index.md)
  - 后端：[`.trellis/spec/backend/index.md`](.trellis/spec/backend/index.md)
  - 前端：[`.trellis/spec/frontend/index.md`](.trellis/spec/frontend/index.md)
  - 工程与门禁：[`.trellis/spec/engineering/index.md`](.trellis/spec/engineering/index.md)
  - 工作流与评审：[`.trellis/spec/workflow/index.md`](.trellis/spec/workflow/index.md)
  - 记忆层指南：[`.trellis/spec/guides/index.md`](.trellis/spec/guides/index.md)
- AI 协作约定：[`AGENTS.md`](AGENTS.md)
