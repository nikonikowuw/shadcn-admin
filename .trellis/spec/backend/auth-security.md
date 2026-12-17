# 认证与安全规范

> 状态：已在 `server/internal/modules/auth/` 落地并通过真实 PostgreSQL 集成测试（含注册/登录/刷新轮换/复用检测家族吊销/CSRF 防护/`argon2id`/角色守卫）。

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
- 底座内置最小角色集合（`user` / `admin`）与路由级角色守卫中间件，角色声明随鉴权上下文写入 `r.Context()`。
- 安全相关随机数严禁使用 `math/rand`，统一使用 `crypto/rand`。
