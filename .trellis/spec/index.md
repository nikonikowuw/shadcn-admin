# Tianshu 项目规范总索引

> 状态：已落地（工程地基与门禁、`auth`/`user`/`role`/`permission`/`auditlog`/`apikey`/`dashboard`/`sysconfig`/`storage`/`asynctask`/`notification`/`mcp` 模块与独立 `sqlc`、React 管理控制台与单二进制嵌入、`init.sh`/`make dev`/多阶段 `Dockerfile` 与 `AGENTS.md`、Prometheus `/metrics`、PG 共享限流与登录锁定、S3 兼容存储驱动、共享 RBAC 缓存版本与单次初始化标记、动态安全/存储/保留策略）。

| 规范域       | 索引路径                                         | 覆盖内容                                                                        |
| :----------- | :----------------------------------------------- | :------------------------------------------------------------------------------ |
| Architecture | [architecture/index.md](./architecture/index.md) | 项目定位、非目标边界、顶层平级布局、单二进制交付、API 与 5 层错误处理契约       |
| Backend      | [backend/index.md](./backend/index.md)           | Go 垂直切片分层、`chi`+`httpx`、`koanf/v2`、`sqlc`+`pgx/v5`+`goose`、认证与安全 |
| Frontend     | [frontend/index.md](./frontend/index.md)         | React+Vite+TS+`shadcn/ui`+TanStack Query、401 Single-Flight 锁、中英双语 i18n   |
| Engineering  | [engineering/index.md](./engineering/index.md)   | Go/前端 Style 校验、`depguard` 边界守卫、测试分层、`Makefile` 入口、Git Commit、Hook 与 CI |
| Workflow     | [workflow/index.md](./workflow/index.md)         | Code Review 分级阻断标准、4 维必查清单与评审交付纪律                                       |
| Guides       | [guides/index.md](./guides/index.md)             | mini-trellis 记忆层与会话规范                                                              |
