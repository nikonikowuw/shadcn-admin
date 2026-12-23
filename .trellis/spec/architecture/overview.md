# 架构总览与核心边界

> 状态：已落地验证（前后端平级目录、`-tags embed_web` 单二进制嵌入、12 个业务模块、`make init`、Prometheus `/metrics`、PG 共享限流与 S3 兼容存储驱动均已就绪）。

## 1. 产品形态与交付边界

- **形态**：前后端一体全栈母版仓库（Starter Template），配合 `Makefile` 与极简初始化脚本复用于新项目。
- **单二进制一体交付**：前端为 SPA；开发期由 Vite 代理 `/api/*` 到 Go 服务，生产期通过 `-tags embed_web` 将 `web/dist` 以 `embed.FS` 嵌入 Go 二进制，线上不运行 Node.js 进程。
- **构建条件隔离**：`web/embed_stub.go`（`!embed_web`）提供默认空桩，`web/embed_prod.go`（`embed_web`）嵌入 `web/dist`，确保纯后端 `go test` / `go run` 不受前端是否已构建阻塞。

## 2. 顶层目录契约

- `server/` 与 `web/` 在仓库根目录平级摆放。
- 仓库根目录保留 `go.mod`、`Makefile`、`docker-compose.yml`、`Dockerfile`、`sqlc.yaml`、`.golangci.yml`、`.editorconfig`、`AGENTS.md` 等顶层编排文件。
- `web/embed_stub.go` 与 `web/embed_prod.go` 归属根 Go Module，`server/` 直接 import `web` 包实现零拷贝静态资源嵌入；禁止通过拷贝临时 `dist` 目录绕过 `//go:embed` 路径限制。

## 3. 底座厚度与外部依赖红线

- **管理台应用底座**：包含横切工程基建与 12 个业务模块——认证与会话管理（`auth`）、RBAC 权限与动态菜单（`user` / `role` / `permission`）、登录与操作审计（`auditlog`）、个人 API Key（`apikey`）、仪表盘聚合（`dashboard`）、动态系统配置与字典（`sysconfig`）、文件存储（`storage`）、异步任务中心（`asynctask`）、站内通知与公告（`notification`）以及只读 Streamable HTTP MCP 服务端（`mcp`）。
- **单一外部依赖（默认）**：默认部署仅依赖 **PostgreSQL**（队列、跨实例 SSE 广播、共享限流桶、存储元数据全部落在 PG）；不内置 Redis、SMTP、独立 MQ。生产容器的默认本地对象与任务产物存放于可写的 `/app/data`，部署时挂载持久卷以跨容器保留。
- **可选多副本扩展路径**（显式配置启用，非默认依赖）：`server.rate_limit_backend=postgres` 共享限流桶 + `storage.driver=s3`（任意 S3 兼容对象存储，`platform/storage.S3Store`）共享文件与任务产物；两者都未启用时多副本会出现限流各自计数、下载 404。SSE 扇出已通过 PG `LISTEN/NOTIFY` 天然支持多副本。
- **明确边界**：不内置业务 CRUD 脚手架代码生成器。
