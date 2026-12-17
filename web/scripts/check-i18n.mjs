import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const webDir = path.resolve(__dirname, '..')
const repoRoot = path.resolve(webDir, '..')

const REQUIRED_LOCALES = ['en-US', 'zh-CN']

function flattenKeys(obj, prefix = '', out = new Set()) {
  if (obj === null || typeof obj !== 'object' || Array.isArray(obj)) {
    if (prefix) out.add(prefix)
    return out
  }
  for (const [k, v] of Object.entries(obj)) {
    const next = prefix ? `${prefix}.${k}` : k
    if (v !== null && typeof v === 'object' && !Array.isArray(v)) {
      flattenKeys(v, next, out)
    } else {
      out.add(next)
    }
  }
  return out
}

function collectLocaleDirs() {
  const dirs = [
    path.join(webDir, 'src/i18n/locales'),
    path.join(repoRoot, 'server/internal/platform/i18n/locales'),
  ]

  const webFeaturesDir = path.join(webDir, 'src/features')
  if (fs.existsSync(webFeaturesDir)) {
    for (const entry of fs.readdirSync(webFeaturesDir, {
      withFileTypes: true,
    })) {
      if (!entry.isDirectory()) continue
      const candidate = path.join(webFeaturesDir, entry.name, 'locales')
      if (fs.existsSync(candidate)) dirs.push(candidate)
    }
  }

  const modulesDir = path.join(repoRoot, 'server/internal/modules')
  if (fs.existsSync(modulesDir)) {
    for (const entry of fs.readdirSync(modulesDir, { withFileTypes: true })) {
      if (!entry.isDirectory()) continue
      const candidate = path.join(modulesDir, entry.name, 'locales')
      if (fs.existsSync(candidate)) dirs.push(candidate)
    }
  }

  return dirs.sort()
}

let hasError = false

for (const dir of collectLocaleDirs()) {
  const relDir = path.relative(repoRoot, dir)
  const keySets = new Map()

  for (const locale of REQUIRED_LOCALES) {
    const filePath = path.join(dir, `${locale}.json`)
    if (!fs.existsSync(filePath)) {
      console.error(`[i18n] Missing ${relDir}/${locale}.json`)
      hasError = true
      continue
    }
    const raw = fs.readFileSync(filePath, 'utf8')
    const parsed = JSON.parse(raw)
    keySets.set(locale, flattenKeys(parsed))
  }

  if (keySets.size !== REQUIRED_LOCALES.length) continue

  const baseLocale = REQUIRED_LOCALES[0]
  const baseKeys = keySets.get(baseLocale)

  for (const otherLocale of REQUIRED_LOCALES.slice(1)) {
    const otherKeys = keySets.get(otherLocale)
    const missingInOther = [...baseKeys].filter((k) => !otherKeys.has(k))
    const extraInOther = [...otherKeys].filter((k) => !baseKeys.has(k))

    if (missingInOther.length > 0) {
      console.error(
        `[i18n] ${relDir}/${otherLocale}.json missing keys from ${baseLocale}.json: ${missingInOther.join(', ')}`
      )
      hasError = true
    }
    if (extraInOther.length > 0) {
      console.error(
        `[i18n] ${relDir}/${otherLocale}.json has extra keys not in ${baseLocale}.json: ${extraInOther.join(', ')}`
      )
      hasError = true
    }
  }
}

if (hasError) {
  process.exit(1)
}

console.log('All frontend and backend i18n locale keys are symmetric.')
