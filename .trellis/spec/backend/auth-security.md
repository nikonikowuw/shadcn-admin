# 认证与安全规范

> 状态：已落地（双 Token 轮换与 10s 并发宽限期、Origin CSRF、数据库 RBAC 共享版本缓存、PG 共享登录锁定、动态安全策略、个人 API Key 与无状态 MCP 鉴权）。

## 1. 双 Token 认证机制

- **Access Token（短效 JWT）**：
  - 仅在前端内存中持有，禁止存入 `localStorage` 或 `sessionStorage`。
  - 通过请求头 `Authorization: Bearer <token>` 传递，天然兼容未来移动端、小程序或 CLI 客户端接入。
- **Refresh Token（长效不透明令牌）**：
  - 数据库 `refresh_tokens` 表仅存储令牌的密码学哈希值，严禁明文落库。
  - Web 端通过 `HttpOnly; SameSite=Lax; Secure`（开发期按配置允许非 HTTPS）Cookie 传递。
  - **轮换与复用检测**：每次刷新在 `FOR UPDATE` 事务内作废旧 Refresh Token 并签发新令牌；若旧令牌经正常替换（`replaced_by` 非空）且在 10 秒宽限期（`refreshReuseGrace`）内被并发重放，返回 `401 AUTH_REFRESH_STALE` 且不撤销会话族、不清除新 Cookie；超过宽限期或无替换记录（如已登出/已吊销）的复用，立即撤销该会话族（Token Family）以阻断令牌窃取。刷新与登出/会话撤销使用同一用户锁串行化；登出撤销整条会话族。刷新须在轮换提交前完成响应准备，暂时性失败不清除 Cookie。

## 2. CSRF 防护

- 对依赖 Cookie 鉴权的状态变更端点（至少包括刷新与登出端点），必须启用 `Origin` / `Sec-Fetch-Site` 校验中间件，拒绝非同源跨站伪造请求。

## 3. 密码与权限边界

- 密码哈希统一使用 **`argon2id`**（使用 `crypto/rand` 生成随机盐，比较采用恒定时间比对）。
- 底座采用纯数据库 RBAC 模型（`roles` / `permissions` / `role_permissions` / `user_roles`，内置 `super_admin` 兜底权限），已移除遗留 `users.role` 列与 `RequireRole` 守卫；接口鉴权统一通过 `auth.RequirePermission` / `auth.RequireAnyPermission` 执行，JWT 与审计日志中的 `role` 标签由 `user_roles` 动态推导（`super_admin` > `admin` > 字典序首个启用角色，无角色时回退 `'user'`）。
- 初始系统设置由 `system_setup_state.completed` 持久化；创建首个 `super_admin` 时在同一事务内锁定状态行并置为完成，管理员删除后也不会重新开放公开初始化接口。
- **权限缓存与撤销生效**：`auth.Service` 对 `HasPermission` / `ListUserPermissionCodes` 使用进程内权限快照缓存（最多 10,000 条、30s TTL 兜底），每次鉴权读取 PostgreSQL `authz_cache_state.version` 并在未命中时校验用户仍为 active。角色、权限、用户状态和授权关系由数据库触发器在写入事务内更新共享版本号，各副本下一次鉴权丢弃旧快照，不依赖应用层的提交后 hook。
- **管理员撤销**：禁用账户时，同一事务撤销其刷新会话及 API Key；管理员重置密码时，同一事务撤销其刷新会话。账户更新先锁用户行，刷新与 API Key 签发沿用同一锁顺序。跨模块的原子撤销由迁移定义的 `revoke_account_credentials` 统一执行，不改动个人修改密码保留当前会话的规则。
- **禁用用户写保护**：`/auth/me` 与头像更新/删除在服务层检查用户为 active；对应 SQL 写入也必须包含 `status = 'active'` 条件，头像上传后若条件更新失败须清理新文件。这样禁用与写操作并发时，已禁用用户的旧 Access JWT 不能继续修改资料或头像。
- 安全相关随机数严禁使用 `math/rand`，统一使用 `crypto/rand`。
- **动态安全策略契约**（`server/internal/platform/security/policy.go` + `app/adapters.go`）：
  - **密码策略**：`security.password_min_length`（`[8, 72]`）与 4 个复杂度开关（大写/小写/数字/特殊符号，`is_public=true`）统一经 `security.ValidatePasswordPolicy` 在 `auth.Register`、`auth.ChangePassword`、`user.Create`、`user.ResetPassword` 执行强校验；密码长度上限统一为 `72`（与 `SetupRequest`/`user/dto.go` 一致），长度按 Unicode 码点计算，前端使用 `Array.from(value).length` 与 Go 的 rune count 对齐。读取策略失败必须 fail-closed 拒绝操作。
  - **注册邮箱后缀白名单**：`security.allowed_email_domains`（`json` 小写域名数组，空数组不限，`null` 或非数组 JSON 均拒绝，**`is_public=false`**）经 `NormalizeEmailDomain` 拒绝通配符/非法域名；必须同时拦截密码注册（`auth.Register`）与 OAuth 首次登录自动注册路径（返回 `403 AUTH_EMAIL_DOMAIN_NOT_ALLOWED`）。
  - **连续登录失败锁定**：`loginGuard` 按 `(email, clientIP)` 键控并支持通过 `security.login_max_attempts`（`[3, 20]`）、`security.login_lock_base_seconds`（`[10, 600]`）、`security.login_lock_max_seconds`（`[base, 86400]`）热更新（均须 **`is_public=false`**）；失败状态以键值 SHA-256 写入 PostgreSQL，多副本共享锁定计数，过期记录由认证清理 Worker 删除。
  - **会话有效期联动**：`auth.refresh_token_ttl_hours`（`[1, 720]`，`is_public=false`）同时驱动 Refresh Token DB 过期时间与 HttpOnly Cookie `MaxAge`，且 `SessionTTLDisplay` 优先由该值派生，避免展示标签与实际 TTL 脱节。
  - **功能开关公开性**：`feature.registration_enabled` 与 `feature.oauth_enabled` 是匿名启动开关，必须保持 `is_public=true`（登录页经 `/configs/public` 决定是否展示注册/OAuth 入口），因此 `isPublicExposureForbidden` 的豁免集为 `publicPasswordPolicyKeys` + `publicFeatureKeys`；其余 `knownIntRangeRules` / `knownBoolKeys` / `security.allowed_email_domains` 仍须 `is_public=false`，敏感键由 `IsSensitiveKey` 统一拦截公开并脱敏审计值。

## 4. 个人 API Key 与 MCP 鉴权契约

- **个人 API Key（`apikey`）**：
  - 使用 `sk_` 固定前缀 + `crypto/rand` 生成；数据库仅持久化 SHA-256 哈希与脱敏前后缀，原始密钥仅在创建响应返回一次。
  - 同一用户下的未吊销 Key 名称按大小写不敏感唯一；签发时强制校验申请 `scopes` 为调用者当前有效权限的子集；用户被禁用时同步吊销其名下全部有效 API Key 与 Refresh Session。Key 校验成功后的 `last_used_at` 更新按 Key 限制为每分钟最多一次，且该元数据写入失败不得拒绝有效密钥认证。
- **MCP Streamable HTTP 鉴权（`mcp`）**：
  - `AuthenticateMCP` 接受个人 API Key（`sk_...`）或 Bearer Access JWT；校验失败统一返回标准 `AppError` 401。
  - `NewHTTPHandler` 必须启用 `Stateless: true, JSONResponse: true`，确保每次 `tools/call` 均使用当次 HTTP 请求的认证上下文与 `scopes`（防止有状态模式下初始化上下文冻结、跨用户 `Mcp-Session-Id` 劫持，以及长连接 SSE 与 `http.Server.WriteTimeout` 冲突）。
  - 工具执行前必须经 `checkToolPermission` 取 **API Key `scopes`（如使用 `sk_`）与用户实时 RBAC 权限（`HasPermission`）的交集**；`/mcp` 路由组与 `/api/v1` 一致启用 `RateLimiter`。
