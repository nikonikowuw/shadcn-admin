# 架构总览与核心边界

> 状态：已落地验证（前后端平级目录、`-tags embed_web` 单二进制嵌入、`auth`/RBAC/审计/API Key/MCP 模块与 `make init` 均已就绪）。

## 1. 产品形态与交付边界

- **形态**：前后端一体全栈母版仓库（Starter Template），配合 `Makefile` 与极简初始化脚本复用于新项目。
- **单二进制一体交付**：前端为 SPA；开发期由 Vite 代理 `/api/*` 到 Go 服务，生产期通过 `-tags embed_web` 将 `web/dist` 以 `embed.FS` 嵌入 Go 二进制，线上不运行 Node.js 进程。
- **构建条件隔离**：`web/embed.go` 默认构建提供空桩，仅在 `-tags embed_web` 时嵌入 `web/dist`，确保纯后端 `go test` / `go run` 不受前端是否已构建阻塞。

## 2. 顶层目录契约

- `server/` 与 `web/` 在仓库根目录平级摆放。
- 仓库根目录保留 `go.mod`、`Makefile`、`docker-compose.yml`、`Dockerfile`、`sqlc.yaml`、`.golangci.yml`、`.editorconfig`、`AGENTS.md` 等顶层编排文件。
- `web/embed.go` 归属根 Go Module，`server/` 直接 import 该包实现零拷贝静态资源嵌入；禁止通过拷贝临时 `dist` 目录绕过 `//go:embed` 路径限制。

## 3. 底座厚度与外部依赖红线

- **管理台应用底座**：包含横切工程基建、认证与会话管理（`auth`）、RBAC 权限与动态菜单（`user` / `role` / `permission`）、登录与操作审计（`auditlog`）、个人 API Key（`apikey`）以及只读 Streamable HTTP MCP 服务端（`mcp`）。
- **单一外部依赖（v1）**：仅依赖 **PostgreSQL**；v1 不内置 Redis、S3/MinIO、SMTP、独立 MQ 等外围中间件。
- **明确边界**：不内置业务 CRUD 脚手架代码生成器。
