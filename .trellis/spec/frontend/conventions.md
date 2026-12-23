# 前端架构与工程规范

> 状态：已落地（React 19 + Vite + TS + Tailwind CSS v4 + `shadcn/ui` 组件 + TanStack Query + Single-Flight 401 刷新锁 + BroadcastChannel 跨标签会话同步 + Vitest 浏览器模式单测 + `-tags embed_web` 单二进制嵌入）。

## 1. 核心技术栈与目录组织

- **栈锁定**：React + Vite + TypeScript + Tailwind CSS + `shadcn/ui` + TanStack Router + TanStack Query + Zustand。
- **按特性组织**：业务代码放在 `web/src/features/` 下（顶层按 `auth`、`dashboard`、`notifications`、`settings`、`system`、`errors` 划分；后台管理子功能统一归入 `web/src/features/system/<subfeature>/` 并共用 `web/src/features/system/locales/`，个人 API Key 归入 `settings/`）；基础组件源码保留在 `web/src/components/ui/`（透明可修改，不绑死黑盒组件库）。
- **基础体验开箱内置**：全局布局壳、暗黑模式切换、语言切换器、全局 Toast 通知、受保护路由（`web/src/routes/_authenticated/route.tsx`）与路由级错误兜底（`GeneralError` / `NotFoundError`）。

## 2. API Client 与 401 Single-Flight 并发刷新锁

- 所有服务端请求必须经过 `web/src/lib/api-client.ts` 统一发送，禁止业务组件直接裸调 `fetch`；`apiClient` 统一收敛 `baseUrl`（默认读取 `VITE_API_BASE_URL ?? "/api/v1"`，业务模块仅传相对路径如 `"/users"`），并自动附加与当前 `react-i18next` 语言同步的 `Accept-Language` 请求头。
- `apiClient` 直接解析 `2xx` JSON（`204 No Content` 返回 `undefined`）；非 `2xx` 响应统一读取错误体 `{ code, message, details? }` 与 `X-Request-ID` 响应头，封装并抛出强类型 `ApiError(status, code, message, details, requestId)`。
- **Access Token 内存管理**：Access Token 仅保存在内存模块中，绝不写入 `localStorage`。
- **Single-Flight 401 刷新锁**：
  - 当并发请求同时收到 `401` 时，仅触发 **1 次** `/api/v1/auth/refresh` 请求，其余并发请求共享同一个刷新 `Promise` 并在获取新 Token 后自动重放一次。
  - 仅明确公开的 `/auth/login`、`/auth/register`、`/auth/refresh`、`/auth/logout`、`/auth/setup-status`、`/auth/setup`、`/auth/oauth/providers` 与 `/auth/oauth/{provider}/start|callback` 端点豁免自动刷新；受保护的 `/auth/me` 与 `/auth/sessions` 必须允许刷新。
  - 登录、登出及账户切换通过 `BroadcastChannel` 同步各标签页内存会话；本地和远程刷新均更新当前标签页的用户资料和菜单权限。远程登出清理 Query 缓存，账户身份改变时先清理旧账户缓存并关闭旧账户的通知流。旧会话请求不得重放到新会话，其错误不得清除新会话。
  - 仅服务端明确拒绝刷新凭据（`401 AUTH_REFRESH_INVALID` 或 `AUTH_REFRESH_REUSED`）时清空内存 Token 并切回未登录态；网络或服务端暂时故障不注销用户。该刷新锁必须配有独立的 `Vitest` 并发竞态单元测试。

## 3. 服务端状态与错误提示

- 服务端数据统一使用 TanStack Query 管理，不在全局 Store 中手工复制服务端列表状态。
- 全局 `QueryCache` / `MutationCache` `onError` 默认触发统一 Toast 提示（附 `request_id`）；具体表单若显式拦截 `VALIDATION_FAILED` 做字段级回显，应避免重复弹出全局 Toast。
  相同状态、错误码与展示文案的并发失败复用 Sonner Toast ID，在同一提示仍可见时合并为一条；请求 ID 保留在提示描述中。
- SSE 流遇到终态 `401` 时复用统一且去重的 session-expired 处理；`403` 只终止该流，不清除登录会话。

## 4. Toast、弹窗与列表设计规范

- **Toast 全局统一**：
  - 全站统一使用 `sonner`（根组件挂载唯一 `<Toaster />`，自动跟随亮/暗色主题），禁止各页面自行实现独立的消息提示条。
  - 操作反馈统一调用 `toast.success` / `toast.error` / `toast.warning`，后端业务错误优先展示 `ApiError.message`。
- **弹窗按主题分类**：
  - **居中弹窗（`Dialog` / `AlertDialog`）**：用于轻量交互、详情查看与不可逆操作的二次确认（如删除确认、退出登录确认 `ConfirmDialog`）。
  - **侧边栏抽屉（`Sheet`）**：用于字段较多的创建/编辑表单、角色权限树分配、复杂筛选或详情侧滑预览，避免遮断主列表上下文。
- **列表设计规范（以 `web/src/features/system/announcements/index.tsx` 为标准模板）**：
  - 统一遵循 `shadcn-admin` 原生数据页结构：顶部标题区 + 右侧主操作按钮（`Create`）、无外层 `Card` 包裹的 `DataTableToolbar`（即时过滤输入框 + 分面筛选 + `View` 列显隐切换）、独立带边框的 `Table`（含空状态与加载态占位）以及底部 `DataTablePagination`；具体间距与样式类名参照标准模板保持一致。
  - **批量操作**：支持批量操作的列表页统一在首列提供全选/单选 `Checkbox`，选中行后通过底部浮动 `DataTableBulkActions` 栏触发批量状态变更或批量删除。
  - **表格行操作列**：统一使用 `...`（`MoreHorizontal`）图标按钮触发 `DropdownMenu` 下拉菜单承载行级操作（编辑、删除等），不在行内平铺多个操作按钮。
  - **父子数据维护**：父级列表与子项列表属于一个管理能力时，按主从关系组织页面；父级保持标准列表，子项可通过带父级标识的子路由进入独立标准列表，避免在同一视图堆叠两套完整列表，侧栏继续高亮父级菜单。
  - **角色列表默认排序**：系统内置角色优先，其余按角色编码升序；后端用 `is_system DESC, code ASC, id ASC` 固定默认顺序，表头仍允许用户交互排序。
  - **表头与数据列对齐**：可排序表头（`DataTableColumnHeader`）触发按钮须抵消 `Button` 默认左内边距，确保表头文字与单元格内容严格左对齐。
- **时间显示规范**：统一经 `web/src/lib/datetime.ts` 按浏览器时区与当前语言格式化，详见 [i18n.md](./i18n.md)。
- **动态运行策略表单与公开参数边界**：
  - 未登录页仅通过 `usePublicConfigs()`（`/api/v1/configs/public`）读取公开展示与前置校验参数（如 `site.name`、`site.logo_url`、`feature.registration_enabled` 与 `passwordPolicy`）；后端校验仍为唯一权威。`site.logo_url` 仅接受服务端派生的 `/api/v1/configs/public/logo...` 受控路径，由统一 `<BrandLogo />` 渲染并在加载失败时回退内置 `<Logo />`，同时由 `PublicConfigTitleSync` 同步/还原浏览器 `<link rel="icon">`。密码输入按 Unicode 码点计数（`Array.from(value).length`），与 Go `utf8.RuneCountInString` 对齐；新密码上限 72 并复用复杂度规则，登录及修改密码时输入的旧密码上限 128。
  - `/system/configs` 在保留通用 `parameters` KV 表与 `auth` Tab 的基础上，提供 `branding` Tab（`BrandingSettings`：站点名称保存 + 自定义 Logo 上传/预览/恢复默认）与结构化 `policies` Tab（`PolicySettings`）：按安全策略、存储与任务策略、数据保留策略分卡片保存；每张卡片通过单次原子 `PUT /api/v1/configs/batch` 提交，由后端在事务提交前统一校验跨字段约束。

## 5. 表单校验策略（约定）

- **总原则**：遵循「早奖励、晚惩罚（Reward Early, Punish Late）」——首次输入不打扰，失焦时校验格式与规则，出错后修正时即时消错，提交时做全量兜底；后端校验始终是唯一真值来源。
- **按场景分流**：
  - **带格式、动态策略或跨字段规则的中长表单**（如创建用户、重置密码、注册、系统配置）：目标约定为 `react-hook-form` 的 `mode: 'onTouched'`（首次失焦触发校验，之后随输入即时重验消错）。
  - **极短表单**（如登录、单字段重命名等 1–2 个简单字段）：保留默认 `onSubmit`，避免过度反馈。
- **禁止的反模式**：
  - 禁止弹窗/表单刚打开就把必填项标红。
  - 禁止首轮输入未完成时提前报格式错误。
  - 禁止仅通过 `disabled` 禁用提交按钮替代校验提示；应允许点击提交并明确指出错误字段。
- **失焦类校验（`onBlur` / `onTouched`）的工程边界**：
  - **跨字段联动**：使用 `zodResolver` 时，`react-hook-form` 在失焦阶段仅更新当前字段错误；当依赖项变更且关联字段已触碰（如修改 `new_password` 且 `confirm_password` 的 `isTouched` 为 `true`），需主动调用 `form.trigger(...)` 同步重验，避免旧错误滞留。
  - **防布局位移吞点击**：弹窗打开自动聚焦首字段时，鼠标点击提交按钮可能在 `mousedown` 阶段触发 `blur` 并因 `<FormMessage />` 撑开表单导致按钮位移、吞掉 `click`；提交按钮需采用 `onMouseDown={(e) => e.preventDefault()}` 或为错误文案预留固定高度规避（全站推广时二选一统一）。
- **当前落地状态**：`web/src/features/system/users/components/user-dialogs.tsx` 已落地 `mode: 'onTouched'`、跨字段实时 `trigger` 与提交按钮防吞点击；`auth`、`roles`、`permissions`、`settings` 等其余表单当前仍为默认 `onSubmit`。
