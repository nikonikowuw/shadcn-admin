# Code Review 规范

> 状态：已生效（供人工评审与 `tianshu-review` 独立子代理共同遵循）。

## 1. 问题分级与合入准入门槛

- **P0（Blocker / 必须拦截）**：
  - 安全漏洞：SQL 注入（含动态 `ORDER BY` 未走白名单）、越权/IDOR、Access Token 落 `localStorage`、Refresh Token 明文落库或缺失复用检测、Cookie 写端点缺失 Origin CSRF 防护、密钥硬编码或敏感信息落日志。
  - 稳定性与数据风险：长事务阻塞 `VACUUM`/锁表、并发竞态、数据损坏、破坏已约定 HTTP API 契约。
  - 工程门禁失败：`make check` 或 `make build` 无法通过。
- **P1（Major / 合并前修复）**：
  - 架构越界：`server/internal/platform/` 反向依赖 `modules/`、跨模块直接查表或调其他模块 Repo、引入 Wire/Fx 等已否决黑盒。
  - 数据库与 SQL 违规：循环查询（N+1）、1:N/M:N 分页滥用 `LEFT JOIN`、使用 `SELECT *`、遗漏外键索引、使用无时区 `TIMESTAMP` 或非 `UUIDv7` 主键、裸返底层数据库错误。
  - 前后端契约与国际化违规：绕过 5 层错误处理或 `apiClient`、漏传 `Accept-Language`、前端硬编码可见文案或固定时区偏移、前后端 `zh-CN`/`en-US` 字典 Key 不对齐。
  - 关键测试缺失：新增核心逻辑、唯一约束冲突或 401 刷新锁改动未补齐对应单测/真实 PG 集成测试。
- **P2（Minor / 建议优化，不强制阻断）**：
  - 命名微调、注释清晰度、局部可读性或轻度重复代码抽离建议。
- **合入标准（Merge Readiness）**：满足 **`P0 == 0` 且 `P1 == 0` 且 `make check` 全绿** 方可合并。

## 2. Tianshu 专属 5 维必查清单

1. **架构与依赖边界**：`server/` 与 `web/` 平级及根 `go.mod`、`web/embed.go` 条件编译桩、`platform` 与 `modules` 单向依赖、`internal/app` 显式装配。
2. **PostgreSQL 与持久化**：`goose` 迁移即 `sqlc` 单一真源、静态 `sqlc` + 动态 `pgx.NamedArgs` 白名单排序、无循环查询、1:N 分页走两次查询、无 `SELECT *`、`UUIDv7` 主键、外键已建索引、`TIMESTAMPTZ`、无长事务、经 `database.MapError` 翻译。
3. **认证与安全**：Access JWT 内存持有、Refresh Token 存哈希与轮换复用检测、Cookie 写端点 CSRF 校验、`argon2id` 密码哈希、`crypto/rand` 安全随机。
4. **API、错误与双语/时区**：纯 HTTP 状态码（含 `204`）+ `X-Request-ID` 响应头、5 层统一错误处理闭环、前端带 `Accept-Language` + 后端轻量错误 `message` i18n fallback、前端文案无硬编码、时间统一经 `web/src/lib/datetime.ts` 按浏览器时区与当前语言展示。
5. **测试、风格与文档同步**：单测与真实 PG 集成测试完整、符合 `.golangci.yml` 与 `ESLint` / `Prettier` 规则；实现落地改动后，须在同一回合更新 `.trellis/spec/` 或 `README` 中过时的“待实现”描述。

## 3. 多专家子代理并行评审机制

- **轻量改动**（单文件、纯文档或纯样式微调）：可由单个独立子代理完成快速评审。
- **核心/多文件改动**（跨前后端、涉及数据库迁移/查询、认证安全、API 契约或核心业务逻辑）：**必须并行启动 4 个独立全新上下文的专家子代理**，各自专注正交维度、互不干扰、评审前不预设立场：
  1. **安全与认证专家（`security-reviewer`）**：专审 SQL 注入与排序白名单、越权/IDOR、双 Token 机制（内存持有、哈希存储、轮换与复用检测）、CSRF 防护、`argon2id`、`crypto/rand`、5xx/日志脱敏与密钥安全。
  2. **数据库与性能专家（`db-perf-reviewer`）**：专审 `goose`/`sqlc` 单一真源、N+1 循环查询、1:N 分页两次查询、`SELECT *`、`UUIDv7` 主键、外键与组合索引、`TIMESTAMPTZ`、长事务风险、`database.MapError` 映射。
  3. **架构与全栈契约专家（`arch-contract-reviewer`）**：专审目录与依赖边界（`platform` 禁引 `modules`、`internal/app` 显式装配、`web/embed.go` 条件编译桩）、纯 HTTP 状态码 + `X-Request-ID`、5 层错误处理闭环、`apiClient` + 401 Single-Flight 锁、前后端双语 i18n 与浏览器时区转换。
  4. **测试与文档同步专家（`quality-docs-reviewer`）**：专审单测与真实 PG 集成测试完整度（核心逻辑、唯一约束冲突、401 并发刷新锁）、代码风格与门禁（`make check` / `make build`），以及代码改动同回合是否同步更新 `.trellis/spec/` 与 `README`。
- **汇总裁决（Lead Aggregator）**：所有专家子代理并行返回后，由主协调者统一**去重合并**、校验冲突意见，按 `P0 → P1 → P2` 排序输出唯一评审结论。

## 4. 评审交付纪律

- **只读与轮次上限**：所有评审子代理严格只读（禁止修改仓库文件）；`review-fix` 循环最多执行 **3 轮**，若第 3 轮仍存在未解决的 `P0`/`P1`，立即停止并升级人工介入（`ESCALATE_HUMAN`）。
- 每条评审意见必须包含：**`文件路径:行号` + 分级（P0/P1/P2） + 所属专家维度 + 问题根因 + 可执行修复方案**，禁止空泛评价或无证据臆测。
- 评审报告须明确给出最终结论（`APPROVE` / `CHANGES_REQUESTED` / `ESCALATE_HUMAN`）及阻断项汇总；存在 `P0` 或 `P1` 时进入 `review-fix` 循环直至清零。
