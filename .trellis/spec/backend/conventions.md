# Go 后端工程与分层规范

> 状态：平台基建、服务入口、模块化 `RouteRegistrar` 显式装配与 `auth`/`user`/`role`/`permission`/`auditlog`/`apikey`/`dashboard`/`sysconfig`/`storage`/`mcp` 模块已落地。

## 1. 目录分层与模块边界

- `server/cmd/server/main.go`：极薄启动入口，只负责加载配置、初始化 `app`、监听系统信号与优雅停机。
- `server/internal/app/`：显式手工装配全部依赖、注册路由与管理后台协程生命周期；不使用 Wire 代码生成或 Fx 反射 DI。
- `server/internal/platform/`：纯横切基础设施（`apperr`、`config`、`database`、`httpx`、`i18n`、`logger`、`middleware`、`security`、`storage`）；**严禁反向依赖 `server/internal/modules/`**（由 `depguard` 强制拦截）。
- `server/internal/modules/<domain>/`：按业务域垂直切片，常规数据模块内聚 `handler.go`、`service.go`、`repo.go`、`dto.go`、`errors.go`、`routes.go`、`i18n.go`（可选）、`locales/`（模块专属错误词条，`embed.FS` 内嵌）、`queries.sql` 与 `internal/<domain>db/`（`sqlc` 生成，由 Go 编译器物理隔离）；纯协议适配模块（如 `mcp`）不持有独立数据库表或 `sqlc` 目标，直接通过窄接口消费下游模块 Service。
- **i18n 归属边界**：`server/internal/platform/i18n` 只提供 `Catalog` / locale 协商机制与平台通用错误码词条；模块错误码词条必须由模块自行内嵌并通过 `LocaleBundles()` 导出，由 `server/internal/app` 显式汇总，严禁在 `platform/i18n/locales/` 中添加模块词条。
- **跨模块协作红线**：模块间仅允许通过 Service 公开方法或显式接口协作，禁止跨模块直接查其他模块的数据表或调用其 Repo。
- **模块内依赖与测试接口边界**：参照 `auth`/`auditlog`/`role`/`apikey`/`mcp` 模块，推荐由消费方定义窄接口（如 `Store`、`UserLister`、`PermissionChecker`），实现方返回具体结构体并隐式满足接口，使业务逻辑可注入内存 Stub 纳入 `make test-unit`（无数据库依赖）；`Handler` 直接依赖 `*Service`，避免逐层套用冗余接口。

## 2. HTTP 路由与参数绑定

- 路由框架使用 **`chi` v5**，保持 100% 标准 `net/http` `http.Handler` 与单一 `r.Context()` 透传。
- 业务 Handler 统一采用 `func(w http.ResponseWriter, r *http.Request) error` 经 `httpx.Wrap` 挂载，禁止在业务 Handler 内散落裸 `w.Write` / `json.NewEncoder`。
- 参数绑定统一走 `httpx.BindJSON[T](r)`（含请求体大小限制防 OOM）与 `httpx.BindQuery[T](r)`，底层复用 `validator/v10`。

## 3. 配置管理（`koanf/v2`）

- 使用 **`koanf/v2`** 分层加载配置，不使用带全局单例的 Viper。
- 加载优先级（从低到高）：结构体默认值 → `server/configs/config.yaml` → 环境变量覆盖（开发期允许加载 `.env`）。
- 加载后立即执行 `validator/v10` 启动校验，缺失关键配置（如数据库连接串、JWT 密钥）须在启动阶段 `fail-fast` 退出。

## 4. 日志、可观测与后台任务

- 全链路统一使用标准库 **`log/slog`** 结构化日志，并从 `context.Context` 自动注入 `request_id`；禁止在业务代码中调用标准库 `log` 或 `fmt.Print*`。
- 必须暴露 `/healthz`（进程存活）与 `/readyz`（PostgreSQL 探活）端点。
- 后台定期任务（如清理过期 Refresh Token）在 `server/internal/app` 统一注册并监听根 `context.Context` 取消信号，保证优雅退出。

## 5. 文件存储边界

- 文件元数据由 `storage` 模块管理，二进制对象通过 `platform/storage.Store` 保存；头像只能经个人头像流程上传，普通 `/files` 上传不得使用 `avatar` 分类。上传可见性由分类策略决定，头像默认为 `authenticated`，导入、导出和附件默认为 `private`，普通上传请求不得覆盖。`DefaultExportTTL` 只作用于导出文件。
- 对 OOXML 文件，ZIP 签名与扩展名只用于初步识别；写入元数据前还须验证包目录、主内容类型、关系和主 XML 根节点。
