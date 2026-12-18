#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

echo "Cleaning example 'item' module while preserving auth, platform, and UI shell..."

rm -rf server/internal/modules/item
rm -f server/migrations/00003_create_items.sql
rm -f server/migrations/00004_create_items_listing_indexes.sql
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

// 4. Remove the item integration test (keep any functions that follow it) and
//    drop items from the shared truncate statement.
editFile("server/internal/app/integration_test.go", (s) => {
  let out = s
    .replace(/^\t"[^"]+\/server\/internal\/modules\/item"\n/m, "")
    .replace(
      "TRUNCATE TABLE items, refresh_tokens, users CASCADE",
      "TRUNCATE TABLE refresh_tokens, users CASCADE",
    );
  const marker = "\nfunc TestIntegrationItemsCRUDDynamicQueryAndIsolation(t *testing.T) {";
  const start = out.indexOf(marker);
  if (start !== -1) {
    const rest = out.slice(start + marker.length);
    const next = rest.indexOf("\nfunc ");
    out = next === -1 ? `${out.slice(0, start).trimEnd()}\n` : out.slice(0, start) + rest.slice(next);
  }
  return out;
});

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

format_failed=0
if command -v pnpm >/dev/null 2>&1 && [[ -d web/node_modules ]]; then
  if ! pnpm --dir web run format >/dev/null; then
    echo "Warning: frontend formatting failed; run 'pnpm --dir web run format' manually." >&2
    format_failed=1
  fi
fi
if command -v golangci-lint >/dev/null 2>&1; then
  if ! golangci-lint fmt ./... >/dev/null; then
    echo "Warning: Go formatting failed; run 'make fmt' manually." >&2
    format_failed=1
  fi
fi

# Post-cleanup verification: fail loudly if the example module left anything behind.
echo "Verifying example module removal..."

verify_failed=0

for path in \
  "server/internal/modules/item" \
  "server/migrations/00003_create_items.sql" \
  "server/migrations/00004_create_items_listing_indexes.sql" \
  "web/src/features/items" \
  "web/src/routes/_authenticated/items"; do
  if [[ -e "${path}" ]]; then
    echo "  [FAIL] ${path} still exists" >&2
    verify_failed=1
  fi
done

scan_residuals() {
  local label="$1"
  local pattern="$2"
  shift 2
  local targets=()
  local target
  for target in "$@"; do
    if [[ -e "${target}" ]]; then
      targets+=("${target}")
    fi
  done
  if [[ ${#targets[@]} -eq 0 ]]; then
    return 0
  fi
  local hits
  hits="$(grep -RInE --exclude-dir=node_modules --exclude-dir=dist -- "${pattern}" "${targets[@]}" 2>/dev/null || true)"
  if [[ -n "${hits}" ]]; then
    echo "  [FAIL] residual ${label} references:" >&2
    echo "${hits}" >&2
    verify_failed=1
  fi
}

# Backend wiring / generated sqlc targets / item migrations.
scan_residuals "server item" 'modules/item|itemdb|ITEM_' server
scan_residuals "app.go item" '\bitems?\b|modules/item' server/internal/app/app.go
scan_residuals "catalog_test.go item" '\bitems?\b|modules/item' server/internal/app/catalog_test.go
scan_residuals "integration_test.go item" '\bitems?\b|modules/item' server/internal/app/integration_test.go
scan_residuals "migrations items" '\bitems\b|create_items' server/migrations
scan_residuals "sqlc item" '\bitems?\b|itemdb|modules/item' sqlc.yaml

# Frontend navigation, routes, locales, and item feature leftovers.
scan_residuals "sidebar item" 'nav\.items|/items|Package' web/src/components/layout/data/sidebar-data.ts
scan_residuals "routeTree items" 'AuthenticatedItems|/items' web/src/routeTree.gen.ts
scan_residuals "locale nav.items" 'nav\.items|"items"|ITEM_' web/src/i18n/locales/en-US.json web/src/i18n/locales/zh-CN.json
scan_residuals "web/src item" 'nav\.items|/api/v1/items|features/items|routes/_authenticated/items|AuthenticatedItems|ITEM_' web/src

# CI / build wiring should not reference the example module either.
scan_residuals "build config item" 'modules/item|itemdb|create_items|/api/v1/items' .github/workflows Makefile Dockerfile docker-compose.yml

if [[ ${verify_failed} -ne 0 ]]; then
  echo "Example 'item' module cleanup verification FAILED; remove the residual references above." >&2
  exit 1
fi

if [[ ${format_failed} -ne 0 ]]; then
  echo "Example 'item' module removed, but formatting failed; run 'make fmt' and 'pnpm --dir web run format'." >&2
  exit 1
fi

echo "Example 'item' module cleaned and verified. Run 'make check' to verify."
