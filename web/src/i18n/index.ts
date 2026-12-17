import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import enUS from './locales/en-US.json'
import zhCN from './locales/zh-CN.json'

export type AppLocale = 'zh-CN' | 'en-US'

const LOCALE_STORAGE_KEY = 'tianshu_locale'

function detectInitialLocale(): AppLocale {
  if (typeof window === 'undefined') return 'zh-CN'
  const saved = window.localStorage.getItem(LOCALE_STORAGE_KEY)
  if (saved === 'en-US' || saved === 'zh-CN') return saved
  return 'zh-CN'
}

void i18n.use(initReactI18next).init({
  resources: {
    'en-US': { translation: enUS },
    'zh-CN': { translation: zhCN },
  },
  lng: detectInitialLocale(),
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
  await i18n.changeLanguage(locale)
}

export default i18n
