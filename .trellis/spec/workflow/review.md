# Code Review 规范

> 状态：已生效（供人工评审与 AI 辅助评审共同遵循）。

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

## 2. Tianshu 专属 4 维必查清单

轻量改动（单文件、纯文档或纯样式微调）可做单次完整检查；跨前后端或涉及迁移、认证安全、API 契约的核心改动，须按以下 4 个正交维度逐项独立审视并去重汇总（按 `P0 → P1 → P2` 排序）：

1. **安全与认证**：SQL 注入与动态 `ORDER BY` 静态白名单、越权/IDOR、双 Token 机制（内存 Access JWT、哈希存储 Refresh Token、轮换 + 10s 宽限期与复用家族吊销）、Cookie 写端点 Origin CSRF 防护、`argon2id`、`crypto/rand`、5xx/MCP/日志脱敏与密钥安全。
2. **数据库与性能**：`goose` 迁移即 `sqlc` 单一真源、静态 `sqlc` + 动态 `pgx.NamedArgs`、无循环查询（N+1）、1:N/M:N 分页两次查询、无 `SELECT *`、`UUIDv7` 主键（含既定例外）、外键与组合索引、`TIMESTAMPTZ`、无长事务、经 `database.MapError` 映射。
3. **架构与全栈契约**：`server/` 与 `web/` 平级及根 `go.mod`、`web/embed_stub.go` / `web/embed_prod.go` 条件编译隔离、`platform` 禁引 `modules`、`internal/app` 显式装配、纯 HTTP 状态码（含 `204`）+ `X-Request-ID`、5 层错误处理闭环、`apiClient` + 401 Single-Flight 锁、前后端双语 i18n 与浏览器时区转换。
4. **测试、风格与文档同步**：单测与真实 PG 集成测试完整度（核心逻辑、唯一约束冲突、401 并发刷新锁）、代码风格与门禁（`make check` / `make build`），以及代码改动同回合是否同步更新 `.trellis/spec/` 与 `README` 中过时的描述。

## 3. 评审交付纪律

- **只读与轮次上限**：评审过程严格只读（禁止在评审阶段顺手改仓库文件）；`review-fix` 循环最多执行 **3 轮**，若第 3 轮仍存在未解决的 `P0`/`P1`，立即停止并升级人工介入（`ESCALATE_HUMAN`）。
- 每条评审意见必须包含：**`文件路径:行号` + 分级（P0/P1/P2） + 所属审查维度 + 问题根因 + 可执行修复方案**，禁止空泛评价或无证据臆测。
- 评审报告须明确给出最终结论（`APPROVE` / `CHANGES_REQUESTED` / `ESCALATE_HUMAN`）及阻断项汇总；存在 `P0` 或 `P1` 时进入 `review-fix` 循环直至清零。
