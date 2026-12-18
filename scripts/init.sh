#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

APP_NAME="${1:-${NAME:-}}"
GO_MODULE="${2:-${MODULE:-}}"
DISPLAY_NAME="${3:-${TITLE:-}}"

if [[ -z "${APP_NAME}" && -t 0 ]]; then
  read -r -p "Application name (lowercase kebab-case, e.g. acme-console): " APP_NAME
fi
if [[ -z "${APP_NAME}" ]]; then
  echo "Usage: scripts/init.sh <app-name> [go-module] [display-name]" >&2
  echo "   or: make init NAME=acme-console MODULE=github.com/acme/console" >&2
  exit 1
fi

if [[ ! "${APP_NAME}" =~ ^[a-z][a-z0-9-]*$ ]]; then
  echo "Error: app name '${APP_NAME}' must match ^[a-z][a-z0-9-]*$" >&2
  exit 1
fi

if [[ -z "${GO_MODULE}" && -t 0 ]]; then
  read -r -p "Go module path [${APP_NAME}]: " GO_MODULE
fi
GO_MODULE="${GO_MODULE:-${APP_NAME}}"

if [[ "${GO_MODULE}" =~ [[:space:]\"\'] ]]; then
  echo "Error: invalid Go module path '${GO_MODULE}'" >&2
  exit 1
fi

APP_SLUG="${APP_NAME//-/_}"

# Environment variable prefix derived from the app name: acme-console -> ACME_CONSOLE_.
# tr keeps this compatible with the stock macOS bash 3.2 (no ${var^^} there).
ENV_PREFIX="$(printf '%s' "${APP_NAME}" | tr '[:lower:]' '[:upper:]' | tr '-' '_')_"

if [[ -z "${DISPLAY_NAME}" ]]; then
  DISPLAY_NAME="$(node -e '
    const name = process.argv[1];
    console.log(name.split("-").map(s => s ? s[0].toUpperCase() + s.slice(1) : "").join(" "));
  ' "${APP_NAME}")"
fi

if command -v openssl >/dev/null 2>&1; then
  JWT_SECRET="$(openssl rand -hex 24)"
else
  JWT_SECRET="$(node -e 'console.log(require("node:crypto").randomBytes(24).toString("hex"))')"
fi

CURRENT_MODULE="$(awk '/^module / {print $2; exit}' go.mod)"
if [[ -z "${CURRENT_MODULE}" ]]; then
  echo "Error: could not read current module path from go.mod" >&2
  exit 1
fi

echo "Initializing project:"
echo "  App Name:     ${APP_NAME}"
echo "  App Slug:     ${APP_SLUG}"
echo "  Env Prefix:   ${ENV_PREFIX}"
echo "  Display Name: ${DISPLAY_NAME}"
echo "  Go Module:    ${CURRENT_MODULE} -> ${GO_MODULE}"

node - "${ROOT_DIR}" "${CURRENT_MODULE}" "${GO_MODULE}" "${APP_NAME}" "${APP_SLUG}" "${DISPLAY_NAME}" "${JWT_SECRET}" "${ENV_PREFIX}" <<'NODE'
const fs = require("node:fs");
const path = require("node:path");

const [rootDir, oldModule, newModule, appName, appSlug, displayName, jwtSecret, envPrefix] = process.argv.slice(2);

function walkGoFiles(dir, out = []) {
  if (!fs.existsSync(dir)) return out;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === "node_modules" || entry.name === "dist" || entry.name === ".git") continue;
      walkGoFiles(full, out);
    } else if (entry.name.endsWith(".go")) {
      out.push(full);
    }
  }
  return out;
}

function replaceFile(relPath, transform) {
  const full = path.join(rootDir, relPath);
  if (!fs.existsSync(full)) return;
  const before = fs.readFileSync(full, "utf8");
  const after = transform(before);
  if (before !== after) {
    fs.writeFileSync(full, after, "utf8");
  }
}

// Merge key=value entries into an env file without clobbering unrelated keys.
function upsertEnvFile(relPath, header, entries) {
  const full = path.join(rootDir, relPath);
  const exists = fs.existsSync(full);
  let lines = exists ? fs.readFileSync(full, "utf8").split("\n") : [header, ""];
  for (const [key, value] of Object.entries(entries)) {
    const index = lines.findIndex((line) => line.startsWith(`${key}=`));
    if (index >= 0) {
      lines[index] = `${key}=${value}`;
    } else {
      lines.push(`${key}=${value}`);
    }
  }
  while (lines.length > 0 && lines[lines.length - 1] === "") lines.pop();
  fs.writeFileSync(full, `${lines.join("\n")}\n`, "utf8");
}

// 1. Update go.mod and all Go import paths.
replaceFile("go.mod", (s) => s.replace(/^module\s+\S+/m, `module ${newModule}`));
for (const dir of ["server", "web"]) {
  for (const goFile of walkGoFiles(path.join(rootDir, dir))) {
    const before = fs.readFileSync(goFile, "utf8");
    const after = before.replaceAll(`"${oldModule}/`, `"${newModule}/`);
    if (before !== after) {
      fs.writeFileSync(goFile, after, "utf8");
    }
  }
}

// 2. Update .golangci.yml module path, gci prefix, and depguard rule.
replaceFile(".golangci.yml", (s) =>
  s
    .replace(`module-path: ${oldModule}`, `module-path: ${newModule}`)
    .replace(`prefix(${oldModule})`, `prefix(${newModule})`)
    .replace(`"${oldModule}/server/internal/modules"`, `"${newModule}/server/internal/modules"`),
);

// 3. Update Makefile defaults and test DB identifiers.
replaceFile("Makefile", (s) =>
  s
    .replace(/^APP_NAME \?= .*$/m, `APP_NAME ?= ${appName}`)
    .replaceAll("tianshu_test", `${appSlug}_test`)
    .replaceAll("POSTGRES_PASSWORD:-tianshu", `POSTGRES_PASSWORD:-${appSlug}`)
    .replaceAll("POSTGRES_USER:-tianshu", `POSTGRES_USER:-${appSlug}`)
    .replaceAll("POSTGRES_DB:-tianshu", `POSTGRES_DB:-${appSlug}`)
    .replaceAll("postgres://tianshu:tianshu@localhost:5432", `postgres://${appSlug}:${appSlug}@localhost:5432`),
);

// 4. Update Docker Compose and Postgres init script.
replaceFile("docker-compose.yml", (s) =>
  s
    .replaceAll("tianshu-postgres", `${appName}-postgres`)
    .replaceAll("tianshu_pg_data", `${appSlug}_pg_data`)
    .replaceAll(":-tianshu}", `:-${appSlug}}`),
);
replaceFile("scripts/postgres/init-test-db.sql", (s) =>
  s.replaceAll("tianshu_test", `${appSlug}_test`),
);

// 5. Update backend config files and defaults.
// The tracked config.yaml stays a dev placeholder (no generated secret written here);
// the real local secret goes to the gitignored root .env below.
replaceFile("server/configs/config.yaml", (s) =>
  s
    .replace(/^  name: .*$/m, `  name: ${appName}`)
    .replace(/^  dsn: .*$/m, `  dsn: postgres://${appSlug}:${appSlug}@localhost:5432/${appSlug}?sslmode=disable`)
    .replace(/^  jwt_issuer: .*$/m, `  jwt_issuer: ${appName}`),
);
replaceFile("server/configs/.env.example", (s) =>
  s
    .replaceAll("TIANSHU_", envPrefix)
    .replace(new RegExp(`^${envPrefix}DATABASE__DSN=.*$`, "m"), `${envPrefix}DATABASE__DSN=postgres://${appSlug}:${appSlug}@localhost:5432/${appSlug}?sslmode=disable`)
    .replace(new RegExp(`^${envPrefix}AUTH__JWT_SECRET=.*$`, "m"), `${envPrefix}AUTH__JWT_SECRET=replace-with-openssl-rand-hex-24`),
);
replaceFile("server/internal/platform/config/config.go", (s) =>
  s
    .replaceAll("TIANSHU_", envPrefix)
    .replace(/Name:\s*"[^"]+"/, `Name: "${appName}"`)
    .replace(/JWTIssuer:\s*"[^"]+"/, `JWTIssuer:       "${appName}"`),
);
replaceFile("server/internal/platform/config/config_test.go", (s) => s.replaceAll("TIANSHU_", envPrefix));
replaceFile("server/internal/modules/auth/handler.go", (s) =>
  s.replace(/const RefreshCookieName = "[^"]+"/, `const RefreshCookieName = "${appSlug}_refresh_token"`),
);

// 6. Update frontend package metadata, title, storage keys, and locale app names.
replaceFile("web/package.json", (s) => {
  const pkg = JSON.parse(s);
  pkg.name = `${appName}-web`;
  return `${JSON.stringify(pkg, null, 2)}\n`;
});
replaceFile("web/index.html", (s) =>
  s.replace(/<title>.*<\/title>/, `<title>${displayName}</title>`),
);
replaceFile("web/src/i18n/index.ts", (s) =>
  s.replace(/LOCALE_STORAGE_KEY = ['"][^'"]+['"]/, `LOCALE_STORAGE_KEY = '${appSlug}_locale'`),
);
replaceFile("web/src/context/theme-provider.tsx", (s) =>
  s.replace(/THEME_COOKIE_NAME = ['"][^'"]+['"]/, `THEME_COOKIE_NAME = '${appSlug}_theme'`),
);
replaceFile("web/src/components/layout/data/sidebar-data.ts", (s) =>
  s
    .replaceAll("'Tianshu User'", `'${displayName} User'`)
    .replaceAll("'user@tianshu.local'", `'user@${appName}.local'`)
    .replaceAll("'Tianshu'", `'${displayName}'`),
);

for (const localeFile of ["web/src/i18n/locales/en-US.json", "web/src/i18n/locales/zh-CN.json"]) {
  replaceFile(localeFile, (s) => {
    const data = JSON.parse(s);
    if (data.app) data.app.name = displayName;
    return `${JSON.stringify(data, null, 2)}\n`;
  });
}

for (const localeFile of ["web/src/features/auth/locales/en-US.json", "web/src/features/auth/locales/zh-CN.json"]) {
  replaceFile(localeFile, (s) => s.replaceAll("Tianshu", displayName));
}

// 7. Sync environment variable prefix in config, Dockerfile, and CI.
replaceFile("Dockerfile", (s) =>
  s.replaceAll("TIANSHU_", envPrefix).replaceAll("tianshu:latest", `${appName}:latest`),
);
replaceFile(".github/workflows/ci.yml", (s) =>
  s
    .replaceAll("TIANSHU_", envPrefix)
    .replaceAll(
      "postgres://tianshu:tianshu@localhost:5432/tianshu_test",
      `postgres://${appSlug}:${appSlug}@localhost:5432/${appSlug}_test`,
    )
    .replaceAll("POSTGRES_USER: tianshu", `POSTGRES_USER: ${appSlug}`)
    .replaceAll("POSTGRES_PASSWORD: tianshu", `POSTGRES_PASSWORD: ${appSlug}`)
    .replaceAll("POSTGRES_DB: tianshu_test", `POSTGRES_DB: ${appSlug}_test`)
    .replaceAll("pg_isready -U tianshu -d tianshu_test", `pg_isready -U ${appSlug} -d ${appSlug}_test`)
    .replaceAll("tianshu_test", `${appSlug}_test`)
    .replaceAll("tianshu:ci", `${appName}:ci`),
);

// 8. Write local dev secrets to the gitignored root .env (merge with existing keys).
upsertEnvFile(
  ".env",
  "# Local development environment generated by scripts/init.sh (gitignored; never commit).",
  {
    [`${envPrefix}DATABASE__DSN`]: `postgres://${appSlug}:${appSlug}@localhost:5432/${appSlug}?sslmode=disable`,
    [`${envPrefix}AUTH__JWT_SECRET`]: jwtSecret,
    [`${envPrefix}AUTH__COOKIE_SECURE`]: "false",
  },
);
NODE

echo ""
echo "  Local .env:   ${ROOT_DIR}/.env (gitignored; generated JWT secret + local DSN)"
echo ""
echo "Initialization complete! Next steps:"
echo "  1. make hooks"
echo "  2. pnpm --dir web install"
echo "  3. make db-up"
echo "  4. make migrate-up"
echo "  5. make dev"
echo ""
echo "Note: git history and remotes were not modified. If you are starting a fresh"
echo "repository, reset git manually (e.g. rm -rf .git && git init)."
