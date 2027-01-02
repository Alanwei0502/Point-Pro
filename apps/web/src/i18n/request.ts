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
  } else if (!hasLocale(routing.locales, locale)) {
    // 明確傳入的值也可能來自使用者輸入（例如查詢參數），
    // 不支援的語系退回預設語系，而不是去載入不存在的訊息檔而出錯。
    locale = routing.defaultLocale;
  }

  return {
    locale,
    // 明確指定時區：伺服器（UTC）與瀏覽器格式化出來的時間才會一致。
    // 目前客群都在台灣；之後若有海外門市，改成依 Location 的時區。
    // 公開示範會換掉，讓畫面固定停在晚餐時間（見 demo/README.md）。
    timeZone: process.env.TIME_ZONE ?? "Asia/Taipei",
    messages: (await import(`../../messages/${locale}.json`)).default,
  };
});
