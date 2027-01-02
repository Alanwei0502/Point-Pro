import { getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { RefreshEvery } from "@/components/refresh-every";
import { OrdersBoard } from "@/features/orders/board";
import { OrderCard } from "@/features/orders/order-card";
import { PauseDialog } from "@/features/pause/pause-dialog";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { dishes, remaining } from "@/lib/order-item";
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

  const now = new Date().getTime();
  const portions = orders.flatMap((o) => o.items.flatMap(dishes)).reduce((sum, d) => sum + remaining(d), 0);

  return (
    <>
      {/* 等了多久會自己改變，不是有人改了資料才更新。 */}
      <RefreshEvery seconds={60} />
      <OrdersBoard
        summary={t("summary", { orders: orders.length, portions })}
        actions={
          <>
            {!orderingPause && <PauseDialog brand={brand.slug} location={location.slug} />}
            {pickupBoard && (
              <ButtonLink href="/pos/pickup" variant="outline">
                {t("pickupBoard")}
              </ButtonLink>
            )}
            <ButtonLink href="/pos/takeout" className="text-xl font-semibold">
              {t("newTakeout")}
            </ButtonLink>
          </>
        }
      >
        {orders.map((o) => (
          <li key={o.id} className="break-inside-avoid md:pb-2">
            <OrderCard
              brand={brand.slug}
              location={location.slug}
              timeZone={timeZone}
              order={o}
              reprintable={kitchenPrinting}
              linePay={linePay.enabled}
              discounts={discounts}
              customMethods={customMethods}
              receipt={receiptPrinting}
              now={now}
            />
          </li>
        ))}
      </OrdersBoard>
    </>
  );
}
