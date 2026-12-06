import { hasLocale } from "next-intl";
import { getRequestConfig } from "next-intl/server";
import { notFound } from "next/navigation";
import * as rootParams from "next/root-params";

import { routing } from "./routing";

// 每個請求載入對應語系的訊息檔。
// 語系來自 app/[locale] 這個 root param（由 proxy.ts 改寫進來），
// 只有 Route Handler、Server Action 這類拿不到 root param 的地方才會明確傳入 locale。
export default getRequestConfig(async ({ locale }) => {
  if (!locale) {
    const param = await rootParams.locale();
    if (!hasLocale(routing.locales, param)) {
      notFound();
    }
    locale = param;
  }

  return {
    locale,
    // 明確指定時區：伺服器（UTC）與瀏覽器格式化出來的時間才會一致。
    // 目前客群都在台灣；之後若有海外門市，改成依 Location 的時區。
    timeZone: "Asia/Taipei",
    messages: (await import(`../../messages/${locale}.json`)).default,
  };
});
