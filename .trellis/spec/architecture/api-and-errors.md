# API 契约与全链路统一错误处理

> 状态：前后端 5 层全链路统一错误处理、纯 HTTP 状态码契约与 `X-Request-ID` 响应头已在阶段 1–3 落地验证。

## 1. HTTP 响应与状态码契约

- 严格遵守纯 HTTP 协议语义（`200` / `201` / `204` / `4xx` / `5xx`），**不套 `{ data, meta, request_id }` 外层信封**，也禁止“全 HTTP 200 + 业务码区分成败”的包装风格。
- **链路追踪头**：所有响应（含 `204` 与错误响应）统一在 HTTP 响应头返回 `X-Request-ID`，不在 JSON 响应体中重复塞入 `request_id`。
- **时间字段契约**：API JSON 中的所有时刻字段统一输出 UTC RFC3339 / ISO-8601 字符串（如 `2026-12-17T02:40:00Z`），由前端按用户浏览器时区与当前语言转换展示。
- **成功响应约定**：
  - 单资源查询 / 创建 / 更新：`200 OK` / `201 Created` 直接返回资源 JSON 对象。
  - 无内容操作（如 `DELETE`、登出）：直接返回 `204 No Content`（无响应体）。
  - 列表 / 分页查询：`200 OK` 返回具名容器对象（不返回裸顶层 JSON 数组）：

```json
{
  "items": [],
  "pagination": {
    "total": 42,
    "page": 1,
    "page_size": 20
  }
}
```

- **失败响应约定**（`4xx` / `5xx`，配合 `X-Request-ID` 响应头）：

```json
{
  "code": "VALIDATION_FAILED",
  "message": "request validation failed",
  "details": [{ "field": "email", "tag": "email" }]
}
```

## 2. 错误码规范

- 业务错误码采用 `SCREAMING_SNAKE_CASE` 语义化字符串（如 `VALIDATION_FAILED`、`AUTH_TOKEN_EXPIRED`、`AUTH_INVALID_CREDENTIALS`、`RESOURCE_NOT_FOUND`、`RESOURCE_CONFLICT`、`INTERNAL_ERROR`）。
- 模块专属错误码以模块名为前缀（如 `AUTH_*`、`USER_*`、`ROLE_*`、`PERMISSION_*`、`AUDIT_LOG_*`、`API_KEY_*`、`TASK_*`、`FILE_*`、`CONFIG_*`、`DICT_*`、`NOTIFICATION_*`、`ANNOUNCEMENT_*`），避免跨模块冲突，并直接作为前端 i18n 映射 Key。
- 模块专属错误码词条由模块自身持有并内嵌（`server/internal/modules/<domain>/locales/`），不得写入 `server/internal/platform/i18n/locales/`；模块导出 `LocaleBundles()`，由 `server/internal/app` 装配阶段显式合并进统一 `i18n.Catalog`，同 locale 重复 Key 启动期 fail-fast。

## 3. 全链路 5 层统一错误处理

1. **错误模型层（`server/internal/platform/apperr`）**：定义统一 `AppError`，包含 `HTTPStatus`、`Code`、`Message`（对外安全文案）、`Details`（字段级校验明细）与 `Cause`（内部原始 error，禁止序列化输出）。
2. **数据层映射（`server/internal/platform/database`）**：通过 `MapError` 统一翻译数据库错误——`pgx.ErrNoRows` 映射为 `404`、`23505`（唯一约束冲突）映射为 `409`、`23503`（外键冲突）映射为 `400/409`、`22P02`（非法输入格式）映射为 `400`。禁止将原始 SQL、表名或约束名泄露给客户端。
3. **参数校验层（`server/internal/platform/httpx`）**：`BindJSON` / `BindQuery` 将 `validator/v10` 错误统一转换为 `422` + `VALIDATION_FAILED` + 结构化 `details`。
4. **HTTP 统一收口、多语言渲染与脱敏（`httpx.Wrap` + `Recover` + `Locale` 中间件）**：
   - 中间件解析请求头 `Accept-Language`（默认回退 `en-US`）写入 `r.Context()`；`httpx.Wrap` 按 `error.code` 与上下文语言通过 `server/internal/platform/i18n` 渲染对应语言的 `message` 返回（平台通用词条与各模块内嵌词条在 `app` 装配阶段合并为同一 `Catalog`）。
   - 已知 `4xx` `AppError`：记录 `slog.Warn`（含 `request_id`、`code`），返回对应语言的安全 `message` 与 `details`。
   - 未知错误、`5xx` 与 `panic`：记录 `slog.Error`（含完整 `Cause` 与堆栈），对客户端强制脱敏，仅返回 `{ "code": "INTERNAL_ERROR", "message": "<按请求语言渲染的通用服务错误文案>" }`（配合 `X-Request-ID` 响应头）。
5. **前端统一接招（`web/src/lib/` + `ErrorBoundary`）**：
   - `apiClient` 每次请求自动携带 `Accept-Language` 请求头（与当前 `react-i18next` 语言同步）；直接解析 `2xx` JSON（`204` 返回 `undefined`）；非 `2xx` 从响应体读取 `{ code, message, details? }` 并从 `X-Request-ID` 响应头提取 `requestId`，统一抛出强类型 `ApiError(status, code, message, details, requestId)`。
   - 展示错误提示时，前端优先按 `code` 查找本地字典；若漏配新 `code`，直接使用后端按请求语言返回的 `message` 作为 fallback。
   - `401` 交由 Single-Flight 并发刷新锁处理（登录与刷新接口本身除外）。
   - TanStack Query 全局 `QueryCache` / `MutationCache` `onError` 默认弹出带 `requestId`（源自 `X-Request-ID` 头）的统一 Toast；表单自行处理 `VALIDATION_FAILED` 字段回显时不重复弹全局 Toast。
   - 顶层 React `ErrorBoundary` 兜底渲染异常，禁止白屏崩溃。

## 4. 运维端点契约

- `/healthz`、`/readyz`、`/metrics` 均挂载在 `/api/v1` 之外，不经过 `RateLimiter`、`AuditMW`、`CORS` 之外的 API 中间件链，也不写入审计日志；`AccessLog` 对它们降级为 Debug 级。
- `GET /metrics` 输出 Prometheus 文本格式（无 JSON 信封），`server.metrics_enabled=false` 时不注册该路由（回退为 SPA/404）。配置 `server.metrics_token` 后必须携带 `Authorization: Bearer <token>`，否则返回 401（纯文本 `unauthorized`，带 `WWW-Authenticate: Bearer`）。抓取请求自身不计入 `tianshu_http_requests_total`。

## 5. `/mcp` Streamable HTTP 契约

- `/mcp` 端点独立于 `/api/v1` REST 路由，运行在无状态 JSON-RPC 模式（`Stateless: true, JSONResponse: true`），经 `RateLimiter` 与 `AuthenticateMCP` 中间件守卫。
- HTTP 认证与限流阶段失败通过 `httpx.Responder` 输出标准 `AppError` JSON 与 `X-Request-ID`；MCP 工具执行失败必须在返回 `CallToolResult` 前经 `sanitizeToolError` 脱敏，仅暴露 `4xx` 安全错误码与文案，对 `5xx` 或非 `AppError` 仅服务端记录日志并固定返回 `INTERNAL_ERROR: internal server error`，严禁泄露 `AppError.Cause`（如底层 SQL 错误）。
