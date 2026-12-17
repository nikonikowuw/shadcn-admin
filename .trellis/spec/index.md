# Tianshu 项目规范总索引

> 状态：已确认项目规范（待实现，仓库尚无业务源码）。实现落地后，须在同一开发回合同步更新对应文档状态与路径。

| 规范域       | 索引路径                                         | 覆盖内容                                                                        |
| :----------- | :----------------------------------------------- | :------------------------------------------------------------------------------ |
| Architecture | [architecture/index.md](./architecture/index.md) | 项目定位、非目标边界、顶层平级布局、单二进制交付、API 与 5 层错误处理契约       |
| Backend      | [backend/index.md](./backend/index.md)           | Go 垂直切片分层、`chi`+`httpx`、`koanf/v2`、`sqlc`+`pgx/v5`+`goose`、认证与安全 |
| Frontend     | [frontend/index.md](./frontend/index.md)         | React+Vite+TS+`shadcn/ui`+TanStack Query、401 Single-Flight 锁、中英双语 i18n   |
| Engineering  | [engineering/index.md](./engineering/index.md)   | Go/前端 Style 校验、`depguard` 边界守卫、测试分层、`Makefile` 入口、Git Commit、Hook 与 CI |
| Workflow     | [workflow/index.md](./workflow/index.md)         | Code Review 分级阻断标准、5 维检查清单与评审交付纪律                                       |
| Guides       | [guides/index.md](./guides/index.md)             | mini-trellis 记忆层与会话规范                                                              |
