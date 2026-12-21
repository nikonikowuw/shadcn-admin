# Frontend 规范索引

> 当前前端基于 `shadcn-admin`（React 19 + Vite + TypeScript + Tailwind CSS v4 + `@tanstack/react-router` + Zustand + TanStack Query + Radix UI）构建，并通过 `@/lib/api-client.ts` 与 `@/stores/auth-store.ts` 对接 Go 后端 `/api/v1`。

| 文档 | 说明 |
| :--- | :--- |
| [conventions.md](./conventions.md) | React+Vite+TS+Tailwind+`shadcn-admin`、TanStack Router 路由守卫、401 刷新锁与跨标签会话同步、角色列表默认排序、错误兜底与表单校验策略 |
| [i18n.md](./i18n.md) | 前后端 i18n 职责切分、Key 对齐校验与浏览器时区/时间本地化格式 |
