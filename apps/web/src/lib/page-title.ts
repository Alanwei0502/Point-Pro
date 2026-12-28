import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";

type Key = Parameters<Awaited<ReturnType<typeof getTranslations<never>>>>[0];

// 頁面標題直接用畫面上已有的翻譯。分頁、瀏覽紀錄與螢幕閱讀器都靠它分辨是哪一頁。
export function titled(key: Key, rest?: Metadata) {
  return async (): Promise<Metadata> => {
    const t = await getTranslations();
    return { ...rest, title: t(key) };
  };
}
