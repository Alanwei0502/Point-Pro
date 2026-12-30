import { getTranslations } from "next-intl/server";
import { redirect } from "next/navigation";

import { guestApi } from "@/lib/api/guest";
import { titled } from "@/lib/page-title";

export const generateMetadata = titled("Shop.pausedTitle", { robots: { index: false } });

// 品牌停用時，顧客的所有頁面都會轉到這裡（見 lib/api/load.ts）。
export default async function PausedPage({ params }: PageProps<"/[locale]/shop/[brand]/paused">) {
  const { brand } = await params;
  const api = await guestApi();
  const [{ error }, t] = await Promise.all([
    api.GET("/shops/{brand}", { params: { path: { brand } } }),
    getTranslations("Shop"),
  ]);
  if (error?.code !== "brand_suspended") {
    redirect("/"); // 已經重新啟用，回到店家首頁。
  }

  return (
    <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-2 px-4 py-10">
      <h1 className="text-3xl font-semibold tracking-tight">{t("pausedTitle")}</h1>
      <p className="text-muted-foreground">{t("pausedHint")}</p>
    </main>
  );
}
