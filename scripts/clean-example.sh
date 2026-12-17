#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

echo "Cleaning example 'item' module while preserving auth, platform, and UI shell..."

rm -rf server/internal/modules/item
rm -f server/migrations/00003_create_items.sql
rm -rf web/src/features/items
rm -rf web/src/routes/_authenticated/items

node - "${ROOT_DIR}" <<'NODE'
const fs = require("node:fs");
const path = require("node:path");

const rootDir = process.argv[2];

function editFile(relPath, fn) {
  const full = path.join(rootDir, relPath);
  if (!fs.existsSync(full)) return;
  const before = fs.readFileSync(full, "utf8");
  const after = fn(before);
  if (before !== after) {
    fs.writeFileSync(full, after, "utf8");
  }
}

// 1. Keep only auth target in sqlc.yaml.
editFile("sqlc.yaml", (s) => {
  const idx = s.indexOf('  - engine: "postgresql"\n    schema: "server/migrations"\n    queries: "server/internal/modules/item/queries.sql"');
  if (idx === -1) return s;
  return `${s.slice(0, idx).trimEnd()}\n`;
});

// 2. Remove item wiring and locale loader from server/internal/app/app.go.
editFile("server/internal/app/app.go", (s) =>
  s
    .replace(/^\t"[^"]+\/server\/internal\/modules\/item"\n/m, "")
    .replace(
      /\n\titemRepo := item\.NewRepo\(pool\)\n\titemSvc := item\.NewService\(itemRepo\)\n\titemHandler := item\.NewHandler\(itemSvc, res, authMW\)\n/,
      "\n",
    )
    .replace(/\n\t\t\titemHandler,/, "")
    .replace(/\n\t\t\{name: "item", load: item\.LocaleBundles\},/, ""),
);

// 3. Remove item assertion from server/internal/app/catalog_test.go.
editFile("server/internal/app/catalog_test.go", (s) =>
  s
    .replace(/^\t"[^"]+\/server\/internal\/modules\/item"\n/m, "")
    .replace(/\n\t\t\{i18n\.LocaleZhCN, item\.CodeNotFound, "目标条目不存在"\},/, ""),
);

// 4. Simplify integration_test.go to keep PG + Auth + Healthz + Security checks.
editFile("server/internal/app/integration_test.go", (s) =>
  s
    .replace(/^\t"[^"]+\/server\/internal\/modules\/item"\n/m, "")
    .replace(
      "TRUNCATE TABLE items, refresh_tokens, users CASCADE",
      "TRUNCATE TABLE refresh_tokens, users CASCADE",
    )
    .replace(/\nfunc TestIntegrationItemsCRUDDynamicQueryAndIsolation\(t \*testing\.T\)[\s\S]*$/, "\n"),
);

// 5. Remove /items navigation entry from sidebar-data.ts.
editFile("web/src/components/layout/data/sidebar-data.ts", (s) =>
  s
    .replace(/^\s*Package,\n/m, "")
    .replace(
      /\n\s*\{\n\s*title: 'nav\.items',\n\s*url: '\/items',\n\s*icon: Package,\n\s*\},/,
      "",
    ),
);

// 6. Clean nav.items from frontend root locales.
for (const file of [
  "web/src/i18n/locales/en-US.json",
  "web/src/i18n/locales/zh-CN.json",
]) {
  editFile(file, (s) => {
    const data = JSON.parse(s);
    if (data.nav) {
      delete data.nav.items;
    }
    return `${JSON.stringify(data, null, 2)}\n`;
  });
}

// 7. Remove generated items route entries from TanStack routeTree.gen.ts.
editFile("web/src/routeTree.gen.ts", (s) =>
  s
    .replace(
      /^import \{ Route as AuthenticatedItemsIndexRouteImport \} from '\.\/routes\/_authenticated\/items\/index'\n/m,
      "",
    )
    .replace(
      /^const AuthenticatedItemsIndexRoute = AuthenticatedItemsIndexRouteImport\.update\(\{\n[\s\S]*?\n\} as any\)\n/m,
      "",
    )
    .replace(/^\s*'\/items\/': typeof AuthenticatedItemsIndexRoute\n/m, "")
    .replace(/^\s*'\/items': typeof AuthenticatedItemsIndexRoute\n/m, "")
    .replace(/^\s*'\/_authenticated\/items\/': typeof AuthenticatedItemsIndexRoute\n/m, "")
    .replace(/^\s*\|\s*'\/items\/'\n/m, "")
    .replace(/^\s*\|\s*'\/items'\n/m, "")
    .replace(/^\s*\|\s*'\/_authenticated\/items\/'\n/m, "")
    .replace(
      /^\s*'\/_authenticated\/items\/': \{\n[\s\S]*?\n\s*\}\n/m,
      "",
    )
    .replace(/^\s*AuthenticatedItemsIndexRoute: typeof AuthenticatedItemsIndexRoute\n/m, "")
    .replace(/^\s*AuthenticatedItemsIndexRoute: AuthenticatedItemsIndexRoute,\n/m, ""),
);
NODE

if command -v pnpm >/dev/null 2>&1 && [[ -d web/node_modules ]]; then
  pnpm --dir web run format >/dev/null 2>&1 || true
fi
if command -v golangci-lint >/dev/null 2>&1; then
  golangci-lint fmt ./... >/dev/null 2>&1 || true
fi

echo "Example 'item' module cleaned. Run 'make check' to verify."
