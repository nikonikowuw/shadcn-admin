<!-- TRELLIS:START -->
# mini-trellis

This project uses mini-trellis as a memory layer. Working knowledge lives under `.trellis/`:

- `.trellis/spec/` — durable contracts (short markdown; read `index.md` first)
- `.trellis/research/` — cross-task research by recurring question (`<topic>.md`; `README.md` is not a topic)
- `.trellis/workspace/` — per-developer journals

Save project knowledge with `/mini-trellis:remember` (Claude/OpenCode), `/mini-trellis-remember` (Pi/OMP/Kiro/Antigravity/Droid/Trae), `$mini-trellis-remember` (Codex/ZCode), or the `mini-trellis-remember` skill (Cursor and DeepSeek Harness). Before proposing a design, changing existing behavior, or answering how this project does something, use the relevant project knowledge. If the current context is insufficient, check `.trellis/index.md` and open the entries that apply. Use `mini-trellis mem recall` when project documents may fill the remaining gap, or `--source history` for original dialogue. If evidence is still insufficient, try one query rewrite grounded in a project term. Stop when the evidence suffices, and skip lookup for unrelated work. Promote lasting boundaries into spec with `mini-trellis-update-spec`.

When the user confirms or corrects a project rule, save it through remember even without an explicit “remember” request, unless they ask not to save. An agreed future policy is recorded as agreed, not implemented. Save findings with evidence that another task can use for a specific decision. Questions, reviews, ordinary edits and unconfirmed proposals need no new record. New installs write notes without an automatic git commit; use `mini-trellis doctor` to check host wiring and `mini-trellis refresh --dry-run` before refreshing assets.

Keep one current rule in the document that already owns it. Preserve conditions with their rules: “when X, do not Y” must not become “never Y.” Unconfirmed scope, exceptions, and implementation choices stay open or are labeled as inference, not added to the contract.

For a confirmed update, use remember to edit the existing topic, verify the saved section once and finish. A journal entry is optional, including in older installations whose stock mini-memory guide required one. For the same event and outcome, link to the original entry as written. For a separate entry requested by the user or a new milestone worth dating, record it and check the entry/index row. Keep status, tests and next steps in the existing plan or report. Complete these authorized steps in the same turn without asking again between writes. Reuse returned file contents while unchanged instead of repeating reads. Journal-only success is not topic success; report partial writes accurately. New notes follow the requested or discussion language; updates preserve the document language.

For a memory-only update, reply with one short sentence linking the actual files updated; expand for conflicts or partial writes. In a development task, include the links briefly with the requested result. Update affected README/docs/spec/research descriptions, including stale implementation status, in the same turn as the code. This maintenance needs no separate remember request or new journal entry.

When recall excerpts already answer the question with source and qualifiers, cite them and stop. Expand only missing context; do not repeat a lookup or fall back to dialogue-only `search` merely to reconfirm sufficient evidence.

Use project knowledge or supply Markdown/text exports when working with earlier ZCode, Kiro, or OMP conversations. To organize selected past sessions or supplied exports into project knowledge, use `mini-trellis-session-insight`, update existing documents, and preserve sources.

mini-trellis does not create or drive tasks.

Managed by mini-trellis. Edits outside this block are preserved.
<!-- TRELLIS:END -->

# Project Engineering Guide

Start from [`.trellis/spec/index.md`](.trellis/spec/index.md) before modifying architecture, database schemas, auth flows, or frontend state management.

## Architecture & Module Boundaries

- **Backend (`server/`)**:
  - `server/internal/platform/` contains cross-cutting packages (`apperr`, `config`, `database`, `httpx`, `i18n`, `logger`, `middleware`, `security`, `storage`). Platform packages must NEVER import `server/internal/modules/*` (enforced by `.golangci.yml` `depguard`).
  - `server/internal/modules/<domain>/` holds self-contained vertical slices (`auth`, `user`, `role`, `permission`, `auditlog`, `apikey`, `storage`: `routes.go`, `handler.go`, `service.go`, `repo.go`, `dto.go`, `errors.go`, `queries.sql`, `internal/<domain>db/`). Pure protocol adapters such as `mcp` omit DB/migrations/`sqlc` and consume narrow service interfaces.
  - `server/internal/app/` wires `/api/v1` modules and mounts `/mcp` behind `RateLimiter` + `mcp.AuthenticateMCP`.
  - `server/migrations/` is the single database schema source of truth (`goose` embedded migrations).
  - Each DB-backed module defines its own `sqlc` target in `sqlc.yaml` generating into `internal/<domain>db/`.
- **Frontend (`web/`)**:
  - `web/src/lib/api-client.ts` is the sole HTTP entrypoint (`baseUrl` defaults to `/api/v1`, attaches `Accept-Language`, holds Access JWT in memory only, enforces Single-Flight 401 refresh lock).
  - `web/src/lib/datetime.ts` converts backend UTC RFC3339 timestamps into the user's browser timezone and active `react-i18next` locale via native `Intl`.
  - `web/src/features/<domain>/` organizes UI pages and module API calls.

## Non-Negotiable Contracts

- **HTTP & Errors**: Pure HTTP status codes (`200`/`201`/`204`/`4xx`/`5xx`) with NO `{ data, meta, request_id }` envelope. Every response carries `X-Request-ID`. Errors return `{ code, message, details? }`. `/mcp` runs stateless Streamable HTTP (`Stateless: true, JSONResponse: true`) and must sanitize tool errors via `sanitizeToolError` so `AppError.Cause` is never exposed to MCP clients.
- **SQL & PostgreSQL 17**: Explicit column lists (no `SELECT *`), UUIDv7 primary keys, `TIMESTAMPTZ` everywhere, `pgx.NamedArgs` via `WhereBuilder` + static sort allowlists for dynamic queries, no N+1 loops.
- **Auth & Security**: Short-lived Access JWT in browser memory only (never `localStorage`), opaque Refresh Token in `HttpOnly; SameSite=Lax` cookie rotated with `FOR UPDATE` + family revocation on reuse, `OriginCSRF` middleware, `argon2id` passwords, RBAC (`auth.RequirePermission`), SHA-256 hashed scoped `sk_` personal API keys (auto-revoked on user disable), and stateless per-request MCP auth (`AuthenticateMCP` + API key scope ∩ RBAC permission).
- **i18n**: Frontend `en-US.json` / `zh-CN.json` and every backend locale directory (`server/internal/platform/i18n/locales/` plus each module's `locales/`) must keep 100% symmetric keys (enforced by `web/scripts/check-i18n.mjs`); modules own their own error message locale files.

## Common Commands

```bash
make hooks          # Enable .githooks (pre-commit + commit-msg)
make db-up          # Start local PostgreSQL 17 (dev + test DBs)
make migrate-up     # Run embedded goose migrations
make dev            # Run Go backend + Vite frontend concurrently
make sqlc           # Regenerate per-module sqlc typed queries
make check          # Full gate: sqlc-verify, golangci-lint, Go unit tests, tsc, ESLint, Prettier, i18n:check, Vitest
make test-int       # Real PostgreSQL integration tests (-tags=integration)
make vuln           # Scan Go dependencies with govulncheck
make build          # Build Vite assets + single binary with -tags embed_web
make init NAME=my-app MODULE=github.com/org/my-app
```
