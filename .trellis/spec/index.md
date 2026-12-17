# Tianshu 项目规范总索引

> 状态：阶段 1（工程地基、平台基建与质量门禁）与阶段 2（`auth` 账号鉴权闭环、`item` 业务样板、`sqlc`、模块化 `RouteRegistrar` 与真实 PG 集成测试）均已落地验证；阶段 3（React 前端与双语 UI）与阶段 4（冷启动脚本与 Dockerfile）待实现。

| 规范域       | 索引路径                                         | 覆盖内容                                                                        |
| :----------- | :----------------------------------------------- | :------------------------------------------------------------------------------ |
| Architecture | [architecture/index.md](./architecture/index.md) | 项目定位、非目标边界、顶层平级布局、单二进制交付、API 与 5 层错误处理契约       |
| Backend      | [backend/index.md](./backend/index.md)           | Go 垂直切片分层、`chi`+`httpx`、`koanf/v2`、`sqlc`+`pgx/v5`+`goose`、认证与安全 |
| Frontend     | [frontend/index.md](./frontend/index.md)         | React+Vite+TS+`shadcn/ui`+TanStack Query、401 Single-Flight 锁、中英双语 i18n   |
| Engineering  | [engineering/index.md](./engineering/index.md)   | Go/前端 Style 校验、`depguard` 边界守卫、测试分层、`Makefile` 入口、Git Commit、Hook 与 CI |
| Workflow     | [workflow/index.md](./workflow/index.md)         | Code Review 分级阻断标准、5 维检查清单与评审交付纪律                                       |
| Guides       | [guides/index.md](./guides/index.md)             | mini-trellis 记忆层与会话规范                                                              |
