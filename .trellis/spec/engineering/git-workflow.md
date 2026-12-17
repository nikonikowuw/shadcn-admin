# Git Commit 与分支协作规范

> 状态：`.githooks/commit-msg` 与 `.githooks/pre-commit` 已落地并可通过 `make hooks` 启用。

## 1. Commit Message 格式（Conventional Commits）

- 统一格式：`<type>(<scope>): <subject>`（无特定域时可省略 `(<scope>)`）。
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
- **`scope` 约定**：优先使用模块或顶层域名称（如 `auth`、`item`、`db`、`httpx`、`i18n`、`web`、`ci`、`spec`、`deps`）。
- **主题行与正文**：
  - 主题行简明扼要，建议不超过 72 字符，末尾不加句号；支持英文或中文（同一衍生仓库内建议保持统一）。
  - 正文（可选）说明变更动机与取舍背景，而非逐行复述 diff。
  - 破坏性变更须在 `type`/`scope` 后加 `!`（如 `feat(api)!: ...`）或在页脚标注 `BREAKING CHANGE:`。

## 2. 本地校验与安全提交红线

- 通过 `lefthook` 的 `commit-msg` Hook 使用轻量正则校验 Commit 标题格式（不引入重型 Node `commitlint` 依赖）。
- 每次提交保持单一清晰意图；禁止把无关格式化、大范围重构与业务功能混入同一提交。
- 严禁提交 `.env`、私钥/密钥、临时构建产物（`web/dist`、编译出的二进制文件）。
- 合并前必须通过完整 `make check`。

## 3. 分支与合并策略

- 主干分支 `main` 保持随时可构建、可发布状态，不直接强推（`git push --force`）。
- 日常开发使用短生命周期特性分支：`feat/<name>`、`fix/<name>`、`chore/<name>`。
- PR 合并默认采用 **Squash Merge**，保持主干历史线性清晰。
