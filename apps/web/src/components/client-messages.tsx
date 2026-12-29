import { NextIntlClientProvider } from "next-intl";
import { getMessages } from "next-intl/server";
import type { ComponentProps, ReactNode } from "react";

import { pick } from "@/i18n/client-messages";

// 把翻譯送到瀏覽器，裡面的 Client Component 才能用 useTranslations。
// 整份約 25 KB，而且每次重新讀取頁面都會再送一次，所以顧客頁用 only 指定需要的幾組。
// Server Component 直接在伺服器讀取，不受影響。
export async function ClientMessages({ only, children }: { only?: Parameters<typeof pick>[1]; children: ReactNode }) {
  const all = await getMessages();
  const messages: ComponentProps<typeof NextIntlClientProvider>["messages"] = only ? pick(all, only) : all;
  return <NextIntlClientProvider messages={messages}>{children}</NextIntlClientProvider>;
}
