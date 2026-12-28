import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { Suspense } from "react";

export const metadata: Metadata = { title: { default: "Point Pro", template: "%s · Point Pro" } };

// 後台每一頁都依登入的人顯示不同內容，沒有可以預先產生的部分，
// 所以在最外層放一個 Suspense，裡面的頁面可以直接讀取登入狀態與網址參數。
export default function AppLayout({ children }: LayoutProps<"/[locale]/app">) {
  return <Suspense fallback={<Loading />}>{children}</Suspense>;
}

async function Loading() {
  const t = await getTranslations("Common");
  return <p className="p-8 text-sm text-muted-foreground">{t("loading")}</p>;
}
