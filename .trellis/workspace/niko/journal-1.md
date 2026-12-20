# Journal - niko (Part 1)

> AI development session journal
> Started: 2026-12-20

---



## Session 1: 数据字典 UI 主从子路由改造
<!-- trellis-session: v=3 fp=26651f810502eb61 -->

**Date**: 2026-12-20
**Task**: 数据字典 UI 主从子路由改造
**Branch**: `main`

### Summary

将数据字典拆为类型列表与字典项子路由，保留权限和 CRUD 交互，补充父子列表规范；测试未运行。
Topics: [.trellis/spec/frontend/conventions.md](../../spec/frontend/conventions.md)

### Git Commits

(No associated commits)


## Session 2: 列表排序字段的索引成本边界
<!-- trellis-session: v=3 fp=0fda858b16c17020 -->

**Date**: 2026-12-20
**Task**: 列表排序字段的索引成本边界
**Branch**: `main`

### Summary

明确服务端分页列表的排序字段须按过滤与排序组合评估索引或代表性执行计划；更新数据库规范与研究记录。
Topics: [.trellis/spec/backend/database.md](../../spec/backend/database.md), [.trellis/research/list-sorting-performance.md](../../research/list-sorting-performance.md)

### Git Commits

(No associated commits)


## Session 3: 角色列表默认排序稳定化
<!-- trellis-session: v=3 fp=b6ee8e7d26eb2234 -->

**Date**: 2026-12-20
**Task**: 角色列表默认排序稳定化
**Branch**: `main`

### Summary

角色列表默认排序改为系统角色优先，再按角色编码和 ID 排序；更新 sqlc 生成查询与前端规范。
Topics: [.trellis/spec/frontend/conventions.md](../../spec/frontend/conventions.md)

### Git Commits

(No associated commits)


## Session 4: 列表分页方式选型
<!-- trellis-session: v=3 fp=09d856e481ca15bf -->

**Date**: 2026-12-20
**Task**: 列表分页方式选型
**Branch**: `main`

### Summary

补充按数据规模、页码访问方式和排序能力选择 OFFSET 或 Keyset 游标的边界，并明确游标需要确定性排序、唯一 tie-breaker 与匹配索引路径。
Topics: [.trellis/spec/backend/database.md](../../spec/backend/database.md), [.trellis/research/list-sorting-performance.md](../../research/list-sorting-performance.md)

### Git Commits

(No associated commits)


## Session 5: 角色权限分配改为侧边抽屉
<!-- trellis-session: v=3 fp=0fc5a8552a3a0ffe -->

**Date**: 2026-12-20
**Task**: 角色权限分配改为侧边抽屉
**Branch**: `main`

### Summary

角色权限分配界面改为右侧 Sheet，加入权限搜索与选择数量，并保留完整权限树的勾选级联语义。
Topics: [.trellis/spec/frontend/conventions.md](../../spec/frontend/conventions.md)

### Git Commits

(No associated commits)


## Session 6: 修复安全审计问题
<!-- trellis-session: v=3 fp=31768556c1c48ae0 -->

**Date**: 2026-08-17
**Task**: 修复安全审计问题
**Branch**: `main`

### Summary

修复初始化重开、跨副本 RBAC 与登录锁定、S3 明文端点、邮箱域名 JSON null、密码 Unicode 长度、API Key 使用时间写入及无用 Axios 依赖问题。
Topics: [.trellis/spec/backend/auth-security.md](../../spec/backend/auth-security.md), [.trellis/spec/backend/database.md](../../spec/backend/database.md), [.trellis/spec/frontend/conventions.md](../../spec/frontend/conventions.md), [.trellis/research/multi-replica-observability.md](../../research/multi-replica-observability.md)

### Main Changes

- 新增 PostgreSQL 初始化完成标记、共享 RBAC 版本和哈希登录失败记录；限制权限缓存容量并校验用户 active 状态。
- 生产 S3 endpoint 强制 HTTPS，邮箱域名配置拒绝 null/非数组 JSON；API Key last_used_at 每分钟最多写一次且写入失败不影响认证。
- 所有密码表单按 Unicode 码点计数并读取动态策略；移除未使用 Axios 并更新 pnpm 锁文件。

### Git Commits

(No associated commits)

### Testing

- 未运行测试或构建；执行 sqlc generate、gofmt、Prettier 格式化与 git diff --check。


## Session 7: 全局错误 Toast 去重
<!-- trellis-session: v=3 fp=718e4ed7ab2095a6 -->

**Date**: 2026-12-20
**Task**: 全局错误 Toast 去重
**Branch**: `main`

### Summary

检查前端错误提示入口后，在共享服务端错误处理器按状态、错误码与展示文案复用 Sonner ID，合并并发重复提示，并同步前端规范。
Topics: [.trellis/spec/frontend/conventions.md](../../spec/frontend/conventions.md)

### Main Changes

- 共享错误处理器为相同可见错误生成稳定 Toast ID，同时保留 request_id 描述。

### Git Commits

(No associated commits)

### Testing

- 未运行测试。
