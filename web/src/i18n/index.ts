import i18n from "i18next";
import { initReactI18next } from "react-i18next";

import enUS from "./locales/en-US.json";
import zhCN from "./locales/zh-CN.json";

export const LOCALE_STORAGE_KEY = "tianshu_locale";
export const SUPPORTED_LOCALES = ["en-US", "zh-CN"] as const;
export type SupportedLocale = (typeof SUPPORTED_LOCALES)[number];

export function normalizeLocale(raw: string | null | undefined): SupportedLocale {
  if (raw?.toLowerCase().startsWith("zh")) {
    return "zh-CN";
  }
  return "en-US";
}

function detectInitialLocale(): SupportedLocale {
  if (typeof window === "undefined") {
    return "en-US";
  }
  try {
    const saved = window.localStorage.getItem(LOCALE_STORAGE_KEY);
    if (saved) {
      return normalizeLocale(saved);
    }
  } catch {
    // Ignore storage access errors in restricted browser contexts.
  }
  return normalizeLocale(window.navigator.language);
}

const initialLocale = detectInitialLocale();

void i18n.use(initReactI18next).init({
  resources: {
    "en-US": { translation: enUS },
    "zh-CN": { translation: zhCN },
  },
  lng: initialLocale,
  fallbackLng: "en-US",
  interpolation: {
    escapeValue: false,
  },
});

if (typeof document !== "undefined") {
  document.documentElement.lang = initialLocale;
}

export function setAppLocale(locale: SupportedLocale): Promise<void> {
  if (typeof window !== "undefined") {
    try {
      window.localStorage.setItem(LOCALE_STORAGE_KEY, locale);
    } catch {
      // Ignore storage access errors.
    }
  }
  if (typeof document !== "undefined") {
    document.documentElement.lang = locale;
  }
  return i18n.changeLanguage(locale).then(() => undefined);
}

export function getActiveLocale(): SupportedLocale {
  return normalizeLocale(i18n.resolvedLanguage ?? i18n.language);
}

export default i18n;
