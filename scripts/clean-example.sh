#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

echo "Cleaning example 'item' module while preserving auth, platform, and UI shell..."

rm -rf server/internal/modules/item
rm -f server/migrations/00003_create_items.sql
rm -rf web/src/features/items

mkdir -p web/src/features/dashboard

cat <<'TSX' > web/src/features/dashboard/home-page.tsx
import { useTranslation } from "react-i18next";

import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { useAuth } from "@/features/auth/auth-context";
import { getBrowserTimeZone } from "@/lib/datetime";

export function HomePage() {
  const { t } = useTranslation();
  const { user } = useAuth();

  return (
    <div className="space-y-5">
      <div>
        <h2 className="text-xl font-semibold tracking-tight">{t("dashboard.title")}</h2>
        <p className="text-sm text-muted-foreground">{t("dashboard.subtitle")}</p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <span>{t("dashboard.welcome", { name: user?.display_name ?? "" })}</span>
            {user?.role ? <Badge variant="secondary">{user.role}</Badge> : null}
          </CardTitle>
          <CardDescription>{t("dashboard.readyDescription")}</CardDescription>
        </CardHeader>
        <CardContent className="text-sm text-muted-foreground">
          {t("auth.browserTimezone")}:{" "}
          <span className="font-mono text-foreground">{getBrowserTimeZone()}</span>
        </CardContent>
      </Card>
    </div>
  );
}
TSX

node - "${ROOT_DIR}" <<'NODE'
const fs = require("node:fs");
const path = require("node:path");

const rootDir = process.argv[2];

function writeFile(relPath, content) {
  fs.writeFileSync(path.join(rootDir, relPath), content, "utf8");
}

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
  const idx = s.indexOf("  - engine: \"postgresql\"\n    schema: \"server/migrations\"\n    queries: \"server/internal/modules/item/queries.sql\"");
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

// 3. Simplify integration_test.go to keep PG + Auth + Healthz + Security checks.
editFile("server/internal/app/integration_test.go", (s) =>
  s
    .replace(/^\t"[^"]+\/server\/internal\/modules\/item"\n/m, "")
    .replace(
      "TRUNCATE TABLE items, refresh_tokens, users CASCADE",
      "TRUNCATE TABLE refresh_tokens, users CASCADE",
    )
    .replace(/\nfunc TestIntegrationItemsCRUDDynamicQueryAndIsolation\(t \*testing\.T\)[\s\S]*$/, "\n"),
);

// 4. Clean backend i18n item keys.
for (const file of [
  "server/internal/platform/i18n/locales/en-US.json",
  "server/internal/platform/i18n/locales/zh-CN.json",
]) {
  editFile(file, (s) => {
    const data = JSON.parse(s);
    delete data.ITEM_NOT_FOUND;
    delete data.ITEM_FORBIDDEN;
    return `${JSON.stringify(data, null, 2)}\n`;
  });
}

// 5. Update frontend router, layout, auth-context, and locales.
writeFile(
  "web/src/routes/app-router.tsx",
  `import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";

import { AppLayout } from "@/components/app-layout";
import { ProtectedRoute, PublicOnlyRoute } from "@/features/auth/auth-context";
import { LoginPage } from "@/features/auth/login-page";
import { RegisterPage } from "@/features/auth/register-page";
import { SettingsPage } from "@/features/auth/settings-page";
import { HomePage } from "@/features/dashboard/home-page";

export function AppRouter() {
  return (
    <BrowserRouter>
      <Routes>
        <Route element={<PublicOnlyRoute />}>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/register" element={<RegisterPage />} />
        </Route>

        <Route element={<ProtectedRoute />}>
          <Route element={<AppLayout />}>
            <Route path="/" element={<HomePage />} />
            <Route path="/settings" element={<SettingsPage />} />
          </Route>
        </Route>

        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  );
}
`,
);

editFile("web/src/features/auth/auth-context.tsx", (s) =>
  s.replace('<Navigate to="/items" replace />', '<Navigate to="/" replace />'),
);
editFile("web/src/features/auth/login-page.tsx", (s) =>
  s.replace('|| "/items"', '|| "/"'),
);
editFile("web/src/features/auth/register-page.tsx", (s) =>
  s.replace('navigate("/items", { replace: true });', 'navigate("/", { replace: true });'),
);

editFile("web/src/components/app-layout.tsx", (s) =>
  s
    .replace(
      '  const currentPageTitle = location.pathname.startsWith("/settings")\n    ? t("nav.settings")\n    : t("nav.items");',
      '  const currentPageTitle = location.pathname.startsWith("/settings")\n    ? t("nav.settings")\n    : t("nav.overview");',
    )
    .replaceAll('to="/items"', 'to="/"')
    .replace('<span>{t("nav.items")}</span>', '<span>{t("nav.overview")}</span>'),
);

for (const [file, navLabel, dash] of [
  [
    "web/src/i18n/locales/en-US.json",
    "Overview",
    {
      title: "Overview",
      subtitle: "Clean workspace ready for your domain modules",
      welcome: "Welcome, {{name}}",
      readyDescription: "Add new backend modules under server/internal/modules/ and frontend features under web/src/features/.",
    },
  ],
  [
    "web/src/i18n/locales/zh-CN.json",
    "工作台概览",
    {
      title: "工作台概览",
      subtitle: "干净的工程起点，随时扩展你自己的业务模块",
      welcome: "你好，{{name}}",
      readyDescription: "在 server/internal/modules/ 新增后端垂直模块，在 web/src/features/ 新增前端业务目录。",
    },
  ],
]) {
  editFile(file, (s) => {
    const data = JSON.parse(s);
    if (data.nav) {
      delete data.nav.items;
      data.nav.overview = navLabel;
    }
    delete data.items;
    if (data.errors) {
      delete data.errors.ITEM_NOT_FOUND;
      delete data.errors.ITEM_FORBIDDEN;
    }
    data.dashboard = dash;
    return `${JSON.stringify(data, null, 2)}\n`;
  });
}

editFile("web/src/features/auth/login-page.test.tsx", (s) =>
  s
    .replace('<Route path="/items" element={<div>Items Workspace</div>} />', '<Route path="/" element={<div>Workspace Home</div>} />')
    .replace('expect(screen.getByText("Items Workspace")).toBeInTheDocument();', 'expect(screen.getByText("Workspace Home")).toBeInTheDocument();'),
);
NODE

if command -v pnpm >/dev/null 2>&1 && [[ -d web/node_modules ]]; then
  pnpm --dir web run fmt >/dev/null
fi
if command -v golangci-lint >/dev/null 2>&1; then
  golangci-lint fmt ./... >/dev/null 2>&1 || true
fi

echo "Example 'item' module cleaned. Run 'make check' to verify."
