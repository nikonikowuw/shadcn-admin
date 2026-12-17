import { readFileSync } from "node:fs";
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

const backendOk = checkPair(
  "backend",
  path.join(repoRoot, "server/internal/platform/i18n/locales/en-US.json"),
  path.join(repoRoot, "server/internal/platform/i18n/locales/zh-CN.json"),
);

if (!frontendOk || !backendOk) {
  process.exit(1);
}
