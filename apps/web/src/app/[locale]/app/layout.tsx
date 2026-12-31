import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { Suspense } from "react";

import { ClientMessages } from "@/components/client-messages";
import { PageSkeleton } from "@/components/page-skeleton";

export async function generateMetadata(): Promise<Metadata> {
  const name = (await getTranslations("Metadata"))("title");
  return { title: { default: name, template: `%s · ${name}` } };
}

// 後台每一頁都依登入的人顯示不同內容，沒有可以預先產生的部分，
// 所以在最外層放一個 Suspense，裡面的頁面可以直接讀取登入狀態與網址參數。
export default function AppLayout({ children }: LayoutProps<"/[locale]/app">) {
  return (
    <ClientMessages>
      <Suspense fallback={<Loading />}>{children}</Suspense>
    </ClientMessages>
  );
}

function Loading() {
  return (
    <div className="mx-auto w-full max-w-6xl px-4 py-8">
      <PageSkeleton />
    </div>
  );
}
