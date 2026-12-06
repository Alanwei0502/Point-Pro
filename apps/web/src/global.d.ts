import type messages from "../messages/zh-TW.json";
import type { routing } from "./i18n/routing";

// 讓 next-intl 知道有哪些語系與訊息 key：打錯 t("...") 的 key 會在編譯時報錯。
declare module "next-intl" {
  interface AppConfig {
    Locale: (typeof routing.locales)[number];
    Messages: typeof messages;
  }
}
