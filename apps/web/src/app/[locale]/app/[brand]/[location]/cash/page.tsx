import { getTranslations } from "next-intl/server";

import { CashCountList } from "@/features/cash/cash-count-list";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { titled } from "@/lib/page-title";

export const generateMetadata = titled("Cash.records");

// 店長查看最近的現金清點。清點只能在門市裝置上做。
export default async function CashRecordsPage({ params }: PageProps<"/[locale]/app/[brand]/[location]/cash">) {
  const { brand, location } = await params;
  const api = await sessionApi();
  const [data, t] = await Promise.all([
    load(api.GET("/brands/{brand}/locations/{location}/cash-counts", { params: { path: { brand, location } } })),
    getTranslations("Cash"),
  ]);
  return (
    <div className="flex max-w-2xl flex-col gap-4">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">{t("records")}</h1>
        <p className="text-sm text-muted-foreground">{t("recordsHint")}</p>
      </div>
      <CashCountList data={data} />
    </div>
  );
}
