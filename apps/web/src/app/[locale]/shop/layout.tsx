import { Suspense } from "react";

import { ClientMessages } from "@/components/client-messages";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { PageSkeleton } from "@/components/page-skeleton";
import { ThemeToggle } from "@/components/theme-toggle";
import { shopNamespaces } from "@/i18n/client-messages";

// 顧客頁面。內容依網址上的品牌決定，而且要反映最新的供應狀態，所以在請求時才產生。
// 語言切換也要放在 Suspense 裡：它要讀取網址，而品牌與門市在建置時還不知道。
export default function ShopLayout({ children }: LayoutProps<"/[locale]/shop">) {
  return (
    <ClientMessages only={shopNamespaces}>
      <Suspense fallback={<Loading />}>
        <header className="mx-auto flex w-full max-w-3xl justify-end gap-2 px-4 pt-4">
          <LocaleSwitcher />
          <ThemeToggle />
        </header>
        {children}
      </Suspense>
    </ClientMessages>
  );
}

function Loading() {
  return (
    <div className="mx-auto w-full max-w-3xl px-4 py-10">
      <PageSkeleton />
    </div>
  );
}
