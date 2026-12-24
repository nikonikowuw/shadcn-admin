# 数据库与持久化规范

> 状态：数据库基建已落地；迁移文件由 `server/migrations/` 统一管理，`sqlc` 按业务模块强类型生成（关闭 `emit_interface`，直接使用 `*<domain>db.Queries`），少量固定 SQL 的平台包与动态查询分别直连 `pgxpool.Pool` / `pgx.NamedArgs`。

## 1. 数据库引擎与迁移

- **PostgreSQL** 为唯一默认数据库引擎；开发与测试环境通过根目录 `docker-compose.yml` 提供独立开发库与测试库。
- Schema 变更只认 **`goose`** 版本化 SQL 迁移文件（位于 `server/migrations/`），经 `embed.FS` 内嵌进二进制；禁止在生产环境使用任何隐式 `AutoMigrate`。
- `sqlc.yaml` 直接指向 `server/migrations/` 作为唯一 Schema 真源，禁止维护第二份重复建表文件。

## 2. 静态查询与动态查询分工

- **静态查询（默认首选，覆盖 80%+ 场景）**：使用 **`sqlc`** 按业务模块分别生成强类型 **`pgx/v5`** 代码——各模块自有 `server/internal/modules/<domain>/queries.sql`，生成至嵌套内部包 `server/internal/modules/<domain>/internal/<domain>db/`，由 Go 编译器物理阻断跨模块直接调用其他模块的 SQL 查询，同时全部模块在 `sqlc.yaml` 中共享唯一 Schema 真源 `server/migrations/` 与 YAML anchor `&pg_overrides`，并关闭 `emit_interface`（直接使用 `*<domain>db.Queries`）。仅含极少量固定 SQL 的平台包（`metrics`、`middleware`）直接经 `pgxpool.Pool` 执行包内 SQL 常量，不单独维护 `sqlc` target。
- **动态查询（多条件筛选、动态排序、可选分页）**：使用 **`pgx/v5` 原生 `pgx.NamedArgs`** + `server/internal/platform/database` 内极薄条件构建辅助，共用同一 `pgxpool.Pool` / `pgx.Tx` 连接。
- **SQL 注入红线**：凡允许客户端指定排序字段（`sort_by`）或方向的动态查询，后端必须通过静态白名单 `map` 映射列名与排序方向，严禁将用户输入直接拼入 `ORDER BY` 或标识符位置。
- **排序能力的性能边界**：静态白名单定义允许的排序字段，不代表所有列表列都应默认开放排序。对可能增长且采用服务端分页的列表，须按实际过滤条件与排序组合审查每个排序字段：应有兼容索引，或在代表性数据规模下通过 `EXPLAIN (ANALYZE, BUFFERS)` 验证执行成本可接受。仅对数据量有严格上限的列表，可接受无索引排序；不得为了让每列可排序而机械增加索引。

## 3. 事务与错误映射

- 跨多条写操作的用例须显式开启 `pgx.Tx` 事务并在 `defer tx.Rollback(ctx)` 兜底。
- **严禁长事务**：打开 `pgx.Tx` 期间仅执行纯数据库读写，禁止在事务内调用外部 HTTP/RPC 或重计算（避免阻塞 PostgreSQL `VACUUM` 引发死元组表膨胀与锁争用）。
- Repo 出口须统一经 `database.MapError(err)` 翻译 `pgx.ErrNoRows` 及 `pgconn.PgError`，不得将数据库底层错误直接透传至 HTTP 响应层。

## 4. 防循环查询（N+1）与批量读写规范

- **严禁在 `for` 循环内执行任何单条 SQL 读或写**。
- **批量读**：统一采用 PostgreSQL 数组参数 `WHERE id = ANY($1::uuid[])`（配合 `pgx/v5` 直接传切片，兼容 `sqlc` 静态编译），禁止手拼动态 `IN (?, ?, ?)`。
- **批量写**：中小批量使用 `INSERT INTO ... SELECT * FROM unnest($1::..., $2::...)` 单语句写入；大批量导入（千行以上）使用 `pgx.CopyFrom` 或 `pgx.Batch`。
- **禁止无界全表拉取**：批处理与导出任务必须分批读取，禁止一次性全量 `SELECT`。

## 5. 复杂查询规范（JOIN vs 两次查询）

- **1 对 1 / 多对 1 关联**：优先单次 `JOIN`（无行膨胀，走主键/外键索引一次 RTT 取齐）。
- **1 对多 / 多对多 + 分页**：**强制采用“两次查询 + Go 内存组装”**——第 1 次查询主表拿到当前页记录与主键集合 `ids`，第 2 次用 `WHERE parent_id = ANY($1::uuid[])` 一次批量查齐子表后在 Service 层按 `map` 组装，避免 `LEFT JOIN` 笛卡尔行膨胀破坏 `LIMIT/OFFSET` 与 `COUNT(*)`。
- **JOIN 表数量上限**：单条 OLTP SQL 原则上不超过 **3 张表 JOIN**；超过时优先拆分为受控批量查询或显式读模型。
- **严禁 `SELECT *`**：全部显式列举列名，保障 `sqlc` 结构体稳定、避免传输无关大字段并利于覆盖索引生效。

## 6. PostgreSQL 主键、索引与分页/时间规范

- **主键 ID 统一 `UUIDv7`**：业务表主键统一使用 PostgreSQL 原生 `UUID` 列（16 字节），由 Go 应用层统一通过 `google/uuid` 的 `uuid.NewV7()` 生成（时间有序防 B-Tree 页分裂、防枚举泄露、前端字符串零精度丢失）；不混用随机 UUIDv4 或自增整型主键。例外：多对多关联表使用复合主键（`user_roles`、`role_permissions`、`announcement_reads`）；自然键配置表使用语义主键（`oauth_providers.provider_key`）；运维/瞬态表按用途选键（`rate_limit_buckets` 用 `bucket_key`，`system_setup_state`/`authz_cache_state` 用布尔单例键，`auth_login_guard` 用 `(email, clientIP)` 的 SHA-256 十六进制摘要）；River 队列相关表（`river_*`）遵循库自有主键定义。
- **River Schema 版本锁定**：`00005_create_river_tables.sql` 是 River 对应版本的 Schema 唯一真相源；`server/migrations/river_schema_test.go` 会对比库内 `river_migration` 版本列表与 `rivermigrate.AllVersions()`，升级 `riverqueue/river` 时必须同步重新导出该迁移，否则单测失败。
- **外键列必建索引**：PostgreSQL 不会自动为外键建索引，所有 `REFERENCES` 外键列必须显式建立 B-Tree 索引。
- **组合索引顺序**：遵循“**等值条件列在前、范围/排序列在后**”（例如 `WHERE user_id = $1 AND status = $2 ORDER BY created_at DESC` 建 `(user_id, status, created_at DESC)` 以消除额外 `Sort`）。
- **局部索引与表达式索引**：邮箱唯一等大小写不敏感约束使用表达式唯一索引（如 `(lower(email))`）；仅查有效记录或软删除场景使用局部索引（如 `WHERE revoked_at IS NULL` / `WHERE deleted_at IS NULL`）缩小体积并避免软删撞唯一键。
- **JSONB 与模糊搜索**：`JSONB` 包含查询使用 `GIN` 索引；禁止对大表无索引执行前导通配 `ILIKE '%kw%'`（需要时显式启用 `pg_trgm` GIN 索引）。
- **索引克制与线上变更安全**：单表索引原则上控制在 5–6 个以内；存量生产大表补建索引须使用 `CREATE INDEX CONCURRENTLY`（配合 `-- +goose NO TRANSACTION`）避免长时间锁写。
- **执行计划验证**：新增多条件动态查询或跨表查询须在合理数据量下通过 `EXPLAIN (ANALYZE, BUFFERS)` 确认命中索引、无意外 `Seq Scan`。
- **分页护栏与方式选择**：所有列表接口必须带 `LIMIT` 并在应用层强制最大页大小（默认 20、上限 100）。分页方式按单个列表的数据规模、访问方式和排序能力选择：需要任意页码跳转的浅分页可用 `LIMIT/OFFSET`；可能持续增长、深翻页或以顺序翻页为主的列表优先评估 Keyset 游标，避免大 `OFFSET` 的扫描成本。
- **游标分页约束**：Keyset 游标必须使用确定性排序，并以唯一键（通常为 `id`）作次级排序；游标条件、允许的排序字段及过滤条件必须与实际索引路径匹配。游标分页适合顺序前进/后退，不直接支持任意页码跳转；如产品需要精确总数，仍须单独评估计数查询成本。
- **时间列统一 `TIMESTAMPTZ`**：全库时间字段统一使用带时区 `TIMESTAMPTZ` 存储 UTC，禁止无时区 `TIMESTAMP`。
