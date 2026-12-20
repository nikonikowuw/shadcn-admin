# API 契约与全链路统一错误处理

> 状态：已落地（纯 HTTP 状态码契约、`X-Request-ID` 响应头、前后端 5 层统一错误处理、运维端点与无状态 `/mcp` 契约）。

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
- 模块专属错误码以模块名为前缀（如 `AUTH_*`、`USER_*`、`ROLE_*`、`PERMISSION_*`、`AUDIT_*`、`API_KEY_*`、`TASK_*`、`FILE_*`、`CONFIG_*`、`DICT_*`、`NOTIFICATION_*`、`ANNOUNCEMENT_*`），避免跨模块冲突，并直接作为前端 i18n 映射 Key。
- 模块错误码词条的目录归属、内嵌合并与启动期重复 Key 检查见 [frontend/i18n.md](../frontend/i18n.md)。

## 3. 全链路 5 层统一错误处理

1. **错误模型层（`server/internal/platform/apperr`）**：定义统一 `AppError`，包含 `HTTPStatus`、`Code`、`Message`（对外安全文案）、`Details`（字段级校验明细）与 `Cause`（内部原始 error，禁止序列化输出）。
2. **数据层映射（`server/internal/platform/database`）**：通过 `MapError` 统一翻译数据库错误——`pgx.ErrNoRows` 映射为 `404`、`23505`（唯一约束冲突）映射为 `409`、`23503`（外键冲突）映射为 `409`、`23514`（CHECK 约束冲突）映射为 `422 VALIDATION_FAILED`、`22P02`（非法输入格式）映射为 `400`。禁止将原始 SQL、表名或约束名泄露给客户端。
3. **参数校验层（`server/internal/platform/httpx`）**：`BindJSON` / `BindQuery` 将 `validator/v10` 错误统一转换为 `422` + `VALIDATION_FAILED` + 结构化 `details`。
4. **HTTP 统一收口、多语言渲染与脱敏（`httpx.Wrap` + `Recover` + `Locale` 中间件）**：
   - 中间件解析请求头 `Accept-Language`（默认回退 `en-US`）写入 `r.Context()`；`httpx.Wrap` 按 `error.code` 与上下文语言通过 `server/internal/platform/i18n` 渲染对应语言的 `message` 返回。
   - 已知 `4xx` `AppError`：记录 `slog.Warn`（含 `request_id`、`code`），返回对应语言的安全 `message` 与 `details`。
   - 未知错误、`5xx` 与 `panic`：记录 `slog.Error`（含完整 `Cause` 与堆栈），对客户端强制脱敏，仅返回 `{ "code": "INTERNAL_ERROR", "message": "<按请求语言渲染的通用服务错误文案>" }`（配合 `X-Request-ID` 响应头）。
5. **前端统一接招（`web/src/lib/` + `AppErrorBoundary`）**：
   - `apiClient` 负责自动携带 `Accept-Language`、将非 `2xx` 统一封装为 `ApiError`（含 `X-Request-ID`）并执行 `401` Single-Flight 刷新；TanStack Query 全局 `QueryCache` / `MutationCache` 负责去重 Toast 提示与字典 fallback，顶层 `AppErrorBoundary` 兜底渲染异常。具体契约见 [frontend/conventions.md](../frontend/conventions.md) 与 [frontend/i18n.md](../frontend/i18n.md)。

## 4. 运维端点契约

- `/healthz`、`/readyz`、`/metrics` 均挂载在 `/api/v1` 之外，经过全局基础中间件（含 `RequestID`、`Locale`、`Metrics`、`AccessLogWithIP`、`Recover`、`CORS`），不经过 `/api/v1` 内的 `RateLimiter` 与 `AuditMW`，也不写入审计日志；`AccessLog` 仅对状态码 `< 400` 的探针/抓取请求降级为 Debug 级（`4xx`/`5xx` 仍记录为 Info）。
- `GET /metrics` 输出 Prometheus 文本格式（无 JSON 信封），`server.metrics_enabled=false` 时不注册该路由（回退为 SPA/404）。配置 `server.metrics_token` 后必须携带 `Authorization: Bearer <token>`，否则返回 401（纯文本 `unauthorized`，带 `WWW-Authenticate: Bearer`）。抓取请求自身不计入 `tianshu_http_requests_total`。

## 5. `/mcp` Streamable HTTP 契约

- `/mcp` 端点独立于 `/api/v1` REST 路由，运行在无状态 JSON-RPC 模式（`Stateless: true, JSONResponse: true`），经 `RateLimiter` 与 `AuthenticateMCP` 中间件守卫。
- HTTP 认证与限流阶段失败通过 `httpx.Responder` 输出标准 `AppError` JSON 与 `X-Request-ID`；MCP 工具执行失败必须在返回 `CallToolResult` 前经 `sanitizeToolError` 脱敏，仅暴露 `4xx` 安全错误码与文案，对 `5xx` 或非 `AppError` 仅服务端记录日志并固定返回 `INTERNAL_ERROR: internal server error`，严禁泄露 `AppError.Cause`（如底层 SQL 错误）。
