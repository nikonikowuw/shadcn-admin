# 前端架构与工程规范

> 状态：前端基础规范已落地；数据字典类型列表与字典项子路由已实现，待验证（React 19 + Vite + TS + Tailwind CSS v4 + `shadcn/ui` 组件 + TanStack Query + Single-Flight 401 并发刷新锁 + Vitest 单测 + `-tags embed_web` 单二进制嵌入）。

## 1. 核心技术栈与目录组织

- **栈锁定**：React + Vite + TypeScript + Tailwind CSS + `shadcn/ui` + TanStack Router + TanStack Query + Zustand。
- **按特性组织**：业务代码放在 `web/src/features/<domain>/`（与 `server/internal/modules/<domain>/` 镜像对应），基础组件源码保留在 `web/src/components/ui/`（透明可修改，不绑死黑盒组件库）。
- **基础体验开箱内置**：全局布局壳、暗黑模式切换、语言切换器、全局 Toast 通知、受保护路由（`web/src/routes/_authenticated/route.tsx`）与路由级错误兜底（`GeneralError` / `NotFoundError`）。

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

## 4. Toast、弹窗与列表设计规范

- **Toast 全局统一**：
  - 全站统一使用 `sonner`（根组件挂载唯一 `<Toaster />`，自动跟随亮/暗色主题），禁止各页面自行实现独立的消息提示条。
  - 操作反馈统一调用 `toast.success` / `toast.error` / `toast.warning`，后端业务错误优先展示 `ApiError.message`。
- **弹窗按主题分类**：
  - **居中弹窗（`Dialog` / `AlertDialog`）**：用于轻量交互、详情查看与不可逆操作的二次确认（如删除确认、退出登录确认 `ConfirmDialog`）。
  - **侧边栏抽屉（`Sheet`）**：用于字段较多的创建/编辑表单、复杂筛选或详情侧滑预览，避免遮断主列表上下文。
- **列表设计规范（以 `web/src/features/system/announcements/index.tsx` 为标准模板）**：
  - 统一遵循 `shadcn-admin` 原生数据页结构：顶部标题区 + 右侧主操作按钮（`Create`）、无外层 `Card` 包裹的 `DataTableToolbar`（即时过滤输入框 + 分面筛选 + `View` 列显隐切换）、独立 `rounded-md border` `Table`（首列 `first:ps-2.5`，含空状态与加载态占位）以及底部 `DataTablePagination`。
  - **批量操作**：支持批量操作的列表页统一在首列提供全选/单选 `Checkbox`（`w-9`），选中行后通过底部浮动 `DataTableBulkActions` 栏触发批量状态变更或批量删除。
  - **表格行操作列**：统一使用 `...`（`MoreHorizontal`）图标按钮触发 `DropdownMenu` 下拉菜单承载行级操作（编辑、删除等），不在行内平铺多个操作按钮。
  - **父子数据维护**：父级列表与子项列表属于一个管理能力时，按主从关系组织页面；父级保持标准列表，子项可通过带父级标识的子路由进入独立标准列表，避免在同一视图堆叠两套完整列表，侧栏继续高亮父级菜单。
  - **表头与数据列对齐**：可排序表头（`DataTableColumnHeader`）触发按钮需带 `-ms-3` 抵消 `Button` 默认左内边距，确保表头文字与单元格内容严格左对齐。
- **时间显示规范**：
  - 统一通过 `web/src/lib/datetime.ts` 的 `formatDateTime` 渲染后端 UTC 时间，基于 `Intl.DateTimeFormat` 自动适配客户端浏览器时区与当前 `i18n` 语言。
