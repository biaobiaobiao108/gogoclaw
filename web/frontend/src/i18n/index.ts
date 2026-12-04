import dayjs from "dayjs"
import "dayjs/locale/en"
import "dayjs/locale/zh-cn"
import localizedFormat from "dayjs/plugin/localizedFormat"
import relativeTime from "dayjs/plugin/relativeTime"
import i18n from "i18next"
import LanguageDetector from "i18next-browser-languagedetector"
import { initReactI18next } from "react-i18next"

import en from "./locales/en.json"
import zh from "./locales/zh.json"

dayjs.extend(relativeTime)
dayjs.extend(localizedFormat)

i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources: {
      en: {
        translation: en,
      },
      zh: {
        translation: zh,
      },
    },
    supportedLngs: ["en", "zh"],
    fallbackLng: "en",
    load: "languageOnly",
    debug: false,

    interpolation: {
      escapeValue: false, // not needed for react as it escapes by default
    },
  })

function syncDocumentLanguage(lng: string) {
  if (lng.startsWith("zh")) {
    dayjs.locale("zh-cn")
    if (typeof document !== "undefined") {
      document.documentElement.lang = "zh-CN"
    }
  } else {
    dayjs.locale("en")
    if (typeof document !== "undefined") {
      document.documentElement.lang = "en"
    }
  }
}

i18n.on("languageChanged", syncDocumentLanguage)
i18n.on("initialized", () => {
  syncDocumentLanguage(i18n.resolvedLanguage ?? i18n.language ?? "en")
})
if (i18n.isInitialized) {
  syncDocumentLanguage(i18n.resolvedLanguage ?? i18n.language ?? "en")
}

export default i18n
