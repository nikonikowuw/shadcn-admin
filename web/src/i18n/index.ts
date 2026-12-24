import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import enUS from './locales/en-US.json'
import zhCN from './locales/zh-CN.json'

type AppLocale = 'zh-CN' | 'en-US'

const LOCALE_STORAGE_KEY = 'tianshu_locale'

type LocaleDict = Record<string, unknown>

const featureLocaleModules = import.meta.glob<{ default: LocaleDict }>(
  '../features/*/locales/*.json',
  { eager: true }
)

function buildResources(base: LocaleDict, locale: AppLocale): LocaleDict {
  const merged: LocaleDict = { ...base }
  for (const [path, mod] of Object.entries(featureLocaleModules)) {
    const match = path.match(/\.\.\/features\/([^/]+)\/locales\/([^/]+)\.json$/)
    if (match && match[2] === locale) {
      const featureName = match[1]
      merged[featureName] = mod.default
    }
  }
  return merged
}

function detectInitialLocale(): AppLocale {
  if (typeof window === 'undefined') return 'zh-CN'
  const saved = window.localStorage.getItem(LOCALE_STORAGE_KEY)
  if (saved === 'en-US' || saved === 'zh-CN') return saved
  return 'zh-CN'
}

const initialLocale = detectInitialLocale()

function syncDocumentLang(locale: AppLocale) {
  if (typeof document !== 'undefined') {
    document.documentElement.lang = locale
  }
}

syncDocumentLang(initialLocale)

void i18n.use(initReactI18next).init({
  resources: {
    'en-US': { translation: buildResources(enUS, 'en-US') },
    'zh-CN': { translation: buildResources(zhCN, 'zh-CN') },
  },
  lng: initialLocale,
  fallbackLng: 'en-US',
  interpolation: {
    escapeValue: false,
  },
})

export function getActiveLocale(): AppLocale {
  return i18n.language === 'en-US' ? 'en-US' : 'zh-CN'
}

export async function setAppLocale(locale: AppLocale): Promise<void> {
  if (typeof window !== 'undefined') {
    window.localStorage.setItem(LOCALE_STORAGE_KEY, locale)
  }
  syncDocumentLang(locale)
  await i18n.changeLanguage(locale)
}

export default i18n
