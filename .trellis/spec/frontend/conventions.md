# 前端架构与工程规范

> 状态：已落地验证（React 19 + Vite + TS + Tailwind CSS v4 + `shadcn/ui` 组件 + TanStack Query + Single-Flight 401 并发刷新锁 + Vitest 单测 + `-tags embed_web` 单二进制嵌入）。

## 1. 核心技术栈与目录组织

- **栈锁定**：React + Vite + TypeScript + Tailwind CSS + `shadcn/ui` + React Router + TanStack Query。
- **按特性组织**：业务代码放在 `web/src/features/<domain>/`（与 `server/internal/modules/<domain>/` 镜像对应），基础组件源码保留在 `web/src/components/ui/`（透明可修改，不绑死黑盒组件库）。
- **基础体验开箱内置**：全局布局壳、暗黑模式切换、语言切换器、全局 Toast 通知、受保护路由（`ProtectedRoute`）与顶层 `ErrorBoundary`。

## 2. API Client 与 401 Single-Flight 并发刷新锁

- 所有服务端请求必须经过 `web/src/lib/api-client.ts` 统一发送，禁止业务组件直接裸调 `fetch`；`apiClient` 统一收敛 `baseUrl`（默认读取 `VITE_API_BASE_URL ?? "/api/v1"`，业务模块仅传相对路径如 `"/items"`），并自动附加与当前 `react-i18next` 语言同步的 `Accept-Language` 请求头。
- `apiClient` 直接解析 `2xx` JSON（`204 No Content` 返回 `undefined`）；非 `2xx` 响应统一读取错误体 `{ code, message, details? }` 与 `X-Request-ID` 响应头，封装并抛出强类型 `ApiError(status, code, message, details, requestId)`。
- **Access Token 内存管理**：Access Token 仅保存在内存模块中，绝不写入 `localStorage`。
- **Single-Flight 401 刷新锁**：
  - 当并发请求同时收到 `401` 时，仅触发 **1 次** `/api/v1/auth/refresh` 请求，其余并发请求共享同一个刷新 `Promise` 并在获取新 Token 后自动重放一次。
  - 登录与刷新端点本身返回 `401` 时**禁止**触发递归刷新；刷新失败后须立即清空内存 Token 并切回未登录态。
  - 该刷新锁必须配有独立的 `Vitest` 并发竞态单元测试。

## 3. 服务端状态与错误提示

- 服务端数据统一使用 TanStack Query 管理，不在全局 Store 中手工复制服务端列表状态。
- 全局 `QueryCache` / `MutationCache` `onError` 默认触发统一 Toast 提示（附 `request_id`）；具体表单若显式拦截 `VALIDATION_FAILED` 做字段级回显，应避免重复弹出全局 Toast。
