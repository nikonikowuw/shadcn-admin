# Git Commit 与分支协作规范

> 状态：`.githooks/commit-msg`、`.githooks/pre-commit` 与 `.gitmessage` 模板已落地，可通过 `make hooks` 一键启用。

## 1. Commit Message 格式（Conventional Commits v1.0.0）

严格遵循 [Conventional Commits v1.0.0](https://www.conventionalcommits.org/en/v1.0.0/) 与 Git 官方提交规范（50/72 原则 + 标准 Git Trailers）：

```text
<type>[optional (<scope>)][optional !]: <description>

[optional body]

[optional footer(s)]
```

- **允许的 `type`**：
  - `feat`：新功能
  - `fix`：缺陷修复
  - `refactor`：不改变外部行为的代码重构
  - `perf`：性能优化
  - `test`：新增或调整测试
  - `docs`：文档与规范更新
  - `chore`：杂项维护、依赖更新、脚手架脚本调整
  - `ci`：CI/CD 配置变更
  - `build`：构建系统、Makefile、Dockerfile 变更
  - `style`：仅代码格式调整（不影响逻辑）
  - `revert`：回滚历史提交
- **`scope` 约定**：优先使用模块或顶层域名称（如 `auth`、`user`、`sysconfig`、`storage`、`db`、`httpx`、`i18n`、`web`、`ci`、`spec`、`deps`）。
- **标题（Header）、正文（Body）与页脚（Footer）**：
  - **Header**：祈使语气（imperative mood），建议 ≤ 50 字符、人工约定不超过 72 字符，末尾不加句号；支持英文或中文（同一衍生仓库内保持统一）。
  - **空行分隔**：Header 与 Body 之间、Body 与 Footer 之间**必须各空一行**。
  - **Body（分级必填）**：
    - `feat`、`fix`、`refactor`、`perf` 及带 `!` 的破坏性变更**必须写 Body**；`style`、`docs`、`chore`、`test`、`ci`、`build`、`revert` 在单点轻量改动时可省略。
    - 采用自然段落（必要时辅以简洁列表），每行建议 ≤ 72 字符，说明 **what changed and why**（变更内容与动机/取舍），不逐行复述 diff，不发明非标准伪标签。
  - **Footer（Git Trailers）**：按 `git interpret-trailers` 规范书写元信息，例如 `BREAKING CHANGE: <description>`、`Refs: #<id>`、`Closes: #<id>`、`Co-authored-by: ...`。

```text
feat(auth): add refresh token rotation and reuse detection

Rotate refresh tokens inside a FOR UPDATE transaction on /auth/refresh
and revoke the entire token family when an already-revoked token is
replayed, preventing silent reuse of stolen tokens.

Refs: #42
```

## 2. 本地校验与安全提交红线

- 执行 `make hooks` 一键启用 `.githooks/pre-commit`、`.githooks/commit-msg` 与仓库根目录 `.gitmessage` 提交模板。
- `.githooks/commit-msg` 使用轻量正则与结构校验（不引入重型 Node `commitlint` 依赖）：检查 Conventional Commits 标题格式、禁句号、标题与正文空行分隔，以及 `feat`/`fix`/`refactor`/`perf`/破坏性提交的正文非空要求（不强制拦截 Header 字符长度）。
- 每次提交保持单一清晰意图；禁止把无关格式化、大范围重构与业务功能混入同一提交。
- **单次提交规模守卫（Small Commits）**：为便于人工与 AI 子代理精准 Review，单次提交的手写代码变更（新增 + 删除，自动排除 `go.sum`、`pnpm-lock.yaml`、`sqlc` 生成代码与 `routeTree.gen.ts`）建议控制在 **≤ 400 行**；`.githooks/pre-commit` 在超过 400 行时发出提醒，超过 **800 行**时默认拦截（确需大提交时可通过 `ALLOW_LARGE_COMMIT=1 git commit ...` 显式放行）。
- 严禁提交 `.env`、私钥/密钥、临时构建产物（`web/dist`、编译出的二进制文件）。
- 合并前必须通过完整 `make check`。

## 3. 分支与合并策略

- 主干分支 `main` 保持随时可构建、可发布状态，不直接强推（`git push --force`）。
- 日常开发使用短生命周期特性分支：`feat/<name>`、`fix/<name>`、`chore/<name>`。
- PR 合并默认采用 **Squash Merge**，保持主干历史线性清晰。
