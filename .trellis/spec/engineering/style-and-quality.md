# 代码风格、静态校验、测试与交付门禁规范

> 状态：全栈静态检查与门禁（Go `.golangci.yml` v2 + `sqlc vet` + 单测/PG 集成测试，前端 `tsc` + `ESLint` + `Prettier` + `i18n:check` + `Vitest`）、`.githooks/`、`Makefile`（含 `init` / `dev` / `build`）、`scripts/init.sh`、多阶段 `Dockerfile` 与 `.github/workflows/ci.yml` 均已全部落地验证。

## 1. Go Style 与静态分析（`.golangci.yml` v2 + `govulncheck`）

- **格式与导入**：启用 `gofumpt` 与 `gci`（标准库 / 第三方 / `tianshu` 本模块三段排序）。
- **正确性与资源泄漏拦截**：启用 `govet`、`staticcheck`、`errcheck`、`errorlint`、`bodyclose`、`sqlclosecheck`、`nilerr`、`contextcheck`、`noctx`、`exhaustive`。
- **安全与可读性**：启用 `gosec`、`revive`、`gocritic`、`misspell`，并在门禁中运行 `govulncheck` 扫描已知 CVE。
- **架构边界硬拦截（`depguard`）**：
  - 禁止 `server/internal/platform/...` 反向 import `server/internal/modules/...`。
  - 禁止业务代码使用标准库 `log`（强制 `log/slog`）。
  - 禁止引入已淘汰驱动 `github.com/lib/pq`。
  - 禁止使用 `math/rand`（安全相关场景用 `crypto/rand`，非安全场景用 `math/rand/v2`）。

## 2. 前端 Style 与静态检查

- 使用 **`ESLint`**（`web/eslint.config.js`）与 **`Prettier`**（`web/.prettierrc`）执行 Lint、Format 与 Import 排序；按需手动运行 `pnpm --dir web run knip` 排查未使用导出与依赖（未纳入 `make check` 与 CI）。
- `web/tsconfig.app.json` 启用严格类型检查（`strict: true`、`noUnusedLocals`、`noUnusedParameters`、`noFallthroughCasesInSwitch`）。
- 仓库根目录提供 `.editorconfig` 统一跨编辑器缩进与 LF 换行规范。

## 3. 测试分层策略

- **后端单测（`make test-unit`）**：纯内存逻辑测试，零外部依赖秒跑。
- **后端集成测试（`make test-int`）**：直连 `docker-compose.yml` 中的独立测试 PostgreSQL（`TEST_DATABASE_URL`），覆盖真实迁移、`auth`、`apikey`、`auditlog`、PG 共享限流等全链路 HTTP → Service → `sqlc`/`pgx` → PG（含唯一约束冲突与事务行为），每用例独立隔离清理。各包共用同一个测试库且会 `TRUNCATE ... CASCADE`，因此 `Makefile` 固定以 `go test -p 1` 串行执行包，避免跨包并发互踩。
- **前端测试**：使用 `Vitest` 浏览器模式（首次需执行 `make test-browser-install`），必须覆盖 `apiClient` 401 Single-Flight 并发刷新锁等核心模块。

## 4. `Makefile` 统一快速启动与门禁

- 根目录 `Makefile` 作为人机共用的唯一标准命令入口，至少提供：
  - `make db-up` / `make migrate-up` / `make dev`：起本地 Docker PG → 执行迁移 → 并行启动 Go（`air`）与 Vite 热重载。
  - `make init`：一键初始化新项目标识（Go module、项目名、环境变量前缀、Docker 名与本地 `.env`）。
  - `make sqlc` / `make sqlc-verify`：重新生成各模块 `sqlc` 代码 / 校验查询与生成物漂移。
  - `make test-unit` / `make test-int`：分跑单测与真实 PG 集成测试。
  - `make check`：完整质量门禁（`sqlc-verify` + `golangci-lint` + `test-unit` + 前端 `tsc` + `ESLint` + `Prettier` + `i18n:check` + `Vitest`）。
  - `make vuln`：`govulncheck ./...` 漏洞扫描。
  - `make build`：构建前端产物并以 `-tags embed_web` 编译单二进制可执行文件。

## 5. 本地 Git Hook 与 CI

- **本地 pre-commit Hook**（`.githooks/pre-commit`，通过 `make hooks` 启用）：提交时仅执行毫秒级格式与 Lint 检查，不阻塞日常提交；重测试与全量构建留给 `make check` 与远程 CI。
- **远程 CI（`.github/workflows/ci.yml`）**：Push / PR 时自动拉起 PostgreSQL 服务并依次执行 `make check`、`make test-int`、`make vuln`、`make build` 与 `docker build`；容器构建后执行迁移并以默认本地存储启动，等待 `/readyz` 通过。
- **AI 协作护栏**：仓库内置派生项目 `AGENTS.md`，要求每次代码改动交付前必须通过 `make check`。
