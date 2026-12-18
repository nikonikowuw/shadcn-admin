# 架构总览与核心边界

> 状态：已落地验证（前后端平级目录、`-tags embed_web` 单二进制嵌入、`auth`/`item` 模块、`make init` 与 `make clean-example` 均已就绪）。

## 1. 产品形态与交付边界

- **形态**：前后端一体全栈母版仓库（Starter Template），配合 `Makefile` 与极简初始化脚本复用于新项目。
- **单二进制一体交付**：前端为 SPA；开发期由 Vite 代理 `/api/*` 到 Go 服务，生产期通过 `-tags embed_web` 将 `web/dist` 以 `embed.FS` 嵌入 Go 二进制，线上不运行 Node.js 进程。
- **构建条件隔离**：`web/embed.go` 默认构建提供空桩，仅在 `-tags embed_web` 时嵌入 `web/dist`，确保纯后端 `go test` / `go run` 不受前端是否已构建阻塞。

## 2. 顶层目录契约

- `server/` 与 `web/` 在仓库根目录平级摆放。
- 仓库根目录保留 `go.mod`、`Makefile`、`docker-compose.yml`、`Dockerfile`、`sqlc.yaml`、`.golangci.yml`、`.editorconfig`、`AGENTS.md` 等顶层编排文件。
- `web/embed.go` 归属根 Go Module，`server/` 直接 import 该包实现零拷贝静态资源嵌入；禁止通过拷贝临时 `dist` 目录绕过 `//go:embed` 路径限制。

## 3. 底座厚度与外部依赖红线

- **L2 通用应用底座**：包含横切工程基建、最小账号鉴权闭环（`auth`）与 1 个标准业务参考样板模块（`item`）。
- **样板模块策略**：新项目初始化时默认保留 `item` 作为 AI Agent 活样板，并由 `Makefile` 提供一键干净剥离命令（同步移除后端模块、迁移、前端页面与测试）。
- **单一外部依赖（v1）**：仅依赖 **PostgreSQL**；v1 不内置 Redis、S3/MinIO、SMTP、独立 MQ 等外围中间件。
- **明确边界**：不内置业务 CRUD 脚手架代码生成器；不做重型后台全家桶（动态菜单、RBAC 权限树、字典、审计面板、文件中心）。
