import { defineRouting } from "next-intl/routing";

// 語系的 cookie 預設關掉瀏覽器就忘記；記住一年。
export const LOCALE_MAX_AGE = 60 * 60 * 24 * 365;

// 支援的語系與預設語系，全專案只在這裡定義。
export const routing = defineRouting({
  locales: ["zh-TW", "en"],
  defaultLocale: "zh-TW",
  // 網址不帶語系（維持 app.takotable.xxx/{brand}/... 的規劃），
  // 語系存在 cookie；第一次造訪時依瀏覽器的 Accept-Language 決定。
  // proxy.ts 會在內部把請求改寫到 app/[locale]/...，使用者看不到。
  localePrefix: "never",
  localeCookie: {
    maxAge: LOCALE_MAX_AGE,
  },
});

export type Locale = (typeof routing.locales)[number];
