import { getTranslations } from "next-intl/server";
import Link from "next/link";

import { buttonVariants } from "@/components/ui/button";
import { OrderCard } from "@/features/orders/order-card";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { getTerminal } from "@/lib/pos";

// 還沒上完的訂單，先點的在前面。
export default async function OrdersPage() {
  const { brand, location } = await getTerminal();
  const api = await apiVia("operator");
  const [{ timeZone, orders }, t] = await Promise.all([
    load(
      api.GET("/brands/{brand}/locations/{location}/orders", {
        params: { path: { brand: brand.slug, location: location.slug } },
      }),
      "/pos",
    ),
    getTranslations("Orders"),
  ]);

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <Link href="/pos/takeout" className={buttonVariants()}>
          {t("newTakeout")}
        </Link>
      </div>
      {orders.length === 0 && <p className="text-muted-foreground">{t("empty")}</p>}
      <div className="grid items-start gap-4 lg:grid-cols-2">
        {orders.map((o) => (
          <OrderCard key={o.id} brand={brand.slug} location={location.slug} timeZone={timeZone} order={o} />
        ))}
      </div>
    </div>
  );
}
