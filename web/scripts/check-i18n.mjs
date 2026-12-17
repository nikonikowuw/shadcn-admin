import { existsSync, readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const webDir = path.resolve(__dirname, "..");
const repoRoot = path.resolve(webDir, "..");

function flattenKeys(obj, prefix = "") {
  const keys = [];
  for (const [k, v] of Object.entries(obj)) {
    const full = prefix ? `${prefix}.${k}` : k;
    if (v && typeof v === "object" && !Array.isArray(v)) {
      keys.push(...flattenKeys(v, full));
    } else {
      keys.push(full);
    }
  }
  return keys.sort();
}

function checkPair(label, pathA, pathB) {
  const dictA = JSON.parse(readFileSync(pathA, "utf8"));
  const dictB = JSON.parse(readFileSync(pathB, "utf8"));
  const keysA = new Set(flattenKeys(dictA));
  const keysB = new Set(flattenKeys(dictB));

  const missingInB = [...keysA].filter((k) => !keysB.has(k));
  const missingInA = [...keysB].filter((k) => !keysA.has(k));

  if (missingInB.length > 0 || missingInA.length > 0) {
    console.error(`[i18n:check] ${label} locale key mismatch:`);
    if (missingInB.length > 0) {
      console.error(`  Missing in ${path.relative(repoRoot, pathB)}: ${missingInB.join(", ")}`);
    }
    if (missingInA.length > 0) {
      console.error(`  Missing in ${path.relative(repoRoot, pathA)}: ${missingInA.join(", ")}`);
    }
    return false;
  }

  console.log(`[i18n:check] ${label}: ${keysA.size} keys aligned.`);
  return true;
}

const frontendOk = checkPair(
  "frontend",
  path.join(webDir, "src/i18n/locales/en-US.json"),
  path.join(webDir, "src/i18n/locales/zh-CN.json"),
);

function backendLocaleDirs() {
  const dirs = [path.join(repoRoot, "server/internal/platform/i18n/locales")];
  const modulesDir = path.join(repoRoot, "server/internal/modules");
  if (!existsSync(modulesDir)) {
    return dirs;
  }
  for (const entry of readdirSync(modulesDir, { withFileTypes: true })) {
    if (!entry.isDirectory()) {
      continue;
    }
    const localesDir = path.join(modulesDir, entry.name, "locales");
    if (existsSync(localesDir)) {
      dirs.push(localesDir);
    }
  }
  return dirs;
}

let backendOk = true;
for (const localesDir of backendLocaleDirs()) {
  backendOk =
    checkPair(
      path.relative(repoRoot, localesDir),
      path.join(localesDir, "en-US.json"),
      path.join(localesDir, "zh-CN.json"),
    ) && backendOk;
}

if (!frontendOk || !backendOk) {
  process.exit(1);
}
