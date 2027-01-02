import { getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { OrderCard } from "@/features/orders/order-card";
import { PauseDialog } from "@/features/pause/pause-dialog";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

export const generateMetadata = titled("Orders.title");

// 還沒上完的訂單，以及還沒有人來拿的外帶。先點的在前面，外帶依取餐時間排列。
export default async function OrdersPage() {
  const { brand, location, orderingPause, receiptPrinting, pickupBoard } = await getTerminal();
  const api = await apiVia("operator");
  const path = { params: { path: { brand: brand.slug, location: location.slug } } };
  const [{ timeZone, orders, kitchenPrinting }, linePay, discounts, customMethods, t] = await Promise.all([
    load(api.GET("/brands/{brand}/locations/{location}/orders", path), "/pos"),
    load(api.GET("/brands/{brand}/locations/{location}/line-pay", path), "/pos"),
    load(api.GET("/brands/{brand}/locations/{location}/discounts", path), "/pos"),
    load(api.GET("/brands/{brand}/locations/{location}/payment-methods", path), "/pos"),
    getTranslations("Orders"),
  ]);

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <div className="flex flex-wrap justify-end gap-2">
          {!orderingPause && <PauseDialog brand={brand.slug} location={location.slug} />}
          {pickupBoard && (
            <ButtonLink href="/pos/pickup" variant="outline">
              {t("pickupBoard")}
            </ButtonLink>
          )}
          <ButtonLink href="/pos/takeout">{t("newTakeout")}</ButtonLink>
        </div>
      </div>
      {orders.length === 0 && <p className="text-muted-foreground">{t("empty")}</p>}
      <div className="grid items-start gap-4 lg:grid-cols-2">
        {orders.map((o) => (
          <OrderCard
            key={o.id}
            brand={brand.slug}
            location={location.slug}
            timeZone={timeZone}
            order={o}
            reprintable={kitchenPrinting}
            linePay={linePay.enabled}
            discounts={discounts}
            customMethods={customMethods}
            receipt={receiptPrinting}
          />
        ))}
      </div>
    </div>
  );
}
