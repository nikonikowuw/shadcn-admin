# 认证与安全规范

> 状态：已在 `server/internal/modules/auth/`、`role/`、`permission/`、`apikey/` 与 `mcp/` 落地并通过单测与真实 PostgreSQL 集成测试（含注册/登录/刷新轮换/复用检测家族吊销/CSRF 防护/`argon2id`/RBAC 守卫/个人 API Key 与无状态 MCP 鉴权）。

## 1. 双 Token 认证机制

- **Access Token（短效 JWT）**：
  - 仅在前端内存中持有，禁止存入 `localStorage` 或 `sessionStorage`。
  - 通过请求头 `Authorization: Bearer <token>` 传递，天然兼容未来移动端、小程序或 CLI 客户端接入。
- **Refresh Token（长效不透明令牌）**：
  - 数据库 `refresh_tokens` 表仅存储令牌的密码学哈希值，严禁明文落库。
  - Web 端通过 `HttpOnly; SameSite=Lax; Secure`（开发期按配置允许非 HTTPS）Cookie 传递。
  - **轮换与复用检测**：每次刷新必须作废旧 Refresh Token 并签发新令牌；若检测到已作废的旧 Refresh Token 被再次提交，立即撤销该会话族（Token Family）以阻断令牌窃取复用。

## 2. CSRF 防护

- 对依赖 Cookie 鉴权的状态变更端点（至少包括刷新与登出端点），必须启用 `Origin` / `Sec-Fetch-Site` 校验中间件，拒绝非同源跨站伪造请求。

## 3. 密码与权限边界

- 密码哈希统一使用 **`argon2id`**（使用 `crypto/rand` 生成随机盐，比较采用恒定时间比对）。
- 底座采用纯数据库 RBAC 模型（`roles` / `permissions` / `role_permissions` / `user_roles`，内置 `super_admin` 兜底权限），已移除遗留 `users.role` 列与 `RequireRole` 守卫；接口鉴权统一通过 `auth.RequirePermission` / `auth.RequireAnyPermission` 执行，JWT 与审计日志中的 `role` 标签由 `user_roles` 动态推导（`super_admin` > `admin` > 字典序首个启用角色，无角色时回退 `'user'`）。
- 安全相关随机数严禁使用 `math/rand`，统一使用 `crypto/rand`。
- **动态安全策略契约**（`server/internal/platform/security/policy.go` + `app/adapters.go`）：
  - **密码策略**：`security.password_min_length`（`[8, 72]`）与 4 个复杂度开关（大写/小写/数字/特殊符号，`is_public=true`）统一经 `security.ValidatePasswordPolicy` 在 `auth.Register`、`auth.ChangePassword`、`user.Create`、`user.ResetPassword` 执行强校验；密码长度上限统一为 `72`（与 `SetupRequest`/`user/dto.go` 一致）。读取策略失败必须 fail-closed 拒绝操作。
  - **注册邮箱后缀白名单**：`security.allowed_email_domains`（`json` 小写域名数组，空数组不限，**`is_public=false`**）经 `NormalizeEmailDomain` 拒绝通配符/非法域名；必须同时拦截密码注册（`auth.Register`）与 OAuth 首次登录自动注册路径（返回 `403 AUTH_EMAIL_DOMAIN_NOT_ALLOWED`）。
  - **连续登录失败锁定**：`loginGuard` 按 `(email, clientIP)` 键控并支持通过 `security.login_max_attempts`（`[3, 20]`）、`security.login_lock_base_seconds`（`[10, 600]`）、`security.login_lock_max_seconds`（`[base, 86400]`）热更新（均须 **`is_public=false`**）。注：当前 `loginGuard` 为进程内 map，多副本部署时实际允许错误次数会按副本数放大，横向扩容需迁移为共享存储。
  - **会话有效期联动**：`auth.refresh_token_ttl_hours`（`[1, 720]`，`is_public=false`）同时驱动 Refresh Token DB 过期时间与 HttpOnly Cookie `MaxAge`，且 `SessionTTLDisplay` 优先由该值派生，避免展示标签与实际 TTL 脱节。

## 4. 个人 API Key 与 MCP 鉴权契约

- **个人 API Key（`apikey`）**：
  - 使用 `sk_` 固定前缀 + `crypto/rand` 生成；数据库仅持久化 SHA-256 哈希与脱敏前后缀，原始密钥仅在创建响应返回一次。
  - 同一用户下的未吊销 Key 名称按大小写不敏感唯一；签发时强制校验申请 `scopes` 为调用者当前有效权限的子集；用户被禁用时同步吊销其名下全部有效 API Key 与 Refresh Session。
- **MCP Streamable HTTP 鉴权（`mcp`）**：
  - `AuthenticateMCP` 接受个人 API Key（`sk_...`）或 Bearer Access JWT；校验失败统一返回标准 `AppError` 401。
  - `NewHTTPHandler` 必须启用 `Stateless: true, JSONResponse: true`，确保每次 `tools/call` 均使用当次 HTTP 请求的认证上下文与 `scopes`（防止有状态模式下初始化上下文冻结、跨用户 `Mcp-Session-Id` 劫持，以及长连接 SSE 与 `http.Server.WriteTimeout` 冲突）。
  - 工具执行前必须经 `checkToolPermission` 取 **API Key `scopes`（如使用 `sk_`）与用户实时 RBAC 权限（`HasPermission`）的交集**；`/mcp` 路由组与 `/api/v1` 一致启用 `RateLimiter`。
