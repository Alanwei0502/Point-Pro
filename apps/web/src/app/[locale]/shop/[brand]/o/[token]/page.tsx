import { getTranslations } from "next-intl/server";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { RefreshEvery } from "@/components/refresh-every";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { CallButtons } from "@/features/calls/call-buttons";
import { Charges } from "@/features/checkout/charges";
import { Ordering } from "@/features/ordering/ordering";
import { OrderItemText } from "@/features/orders/order-item-text";
import { guestApi } from "@/lib/api/guest";
import { load } from "@/lib/api/load";
import { titled } from "@/lib/page-title";
import { pageVersion } from "@/lib/page-version";
import { getShopMenu } from "@/lib/shop";

import { payByLinePay, placeOrder } from "./actions";

// 網址本身就是憑證：不讓搜尋引擎收錄，也不把網址帶給外部網站。
export const generateMetadata = titled("Visit.order", { robots: { index: false }, referrer: "no-referrer" });

// 顧客掃桌上的 QR code 點餐。
export default async function GuestOrderPage({ params }: PageProps<"/[locale]/shop/[brand]/o/[token]">) {
  const { token } = await params;
  const api = await guestApi();
  const [visit, t] = await Promise.all([
    load(api.POST("/visits/lookup", { body: { token } })),
    getTranslations("GuestOrder"),
  ]);

  return (
    <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-8 px-4 py-10">
      <header>
        <p className="text-muted-foreground">
          {visit.brand.name} {visit.location.name}
        </p>
        <h1 className="text-3xl font-semibold tracking-tight">
          {visit.ended ? t("ended") : t("table", { tables: visit.tables.join("、") })}
        </h1>
        {/* 點餐之前就要知道，不能等到結帳才發現。 */}
        {visit.charges.serviceChargePercent > 0 && !visit.paid && (
          <p className="text-sm text-muted-foreground">{t("serviceCharge", { percent: visit.charges.serviceChargePercent })}</p>
        )}
      </header>
      {visit.ended ? (
        <p className="text-muted-foreground">{t("endedHint")}</p>
      ) : (
        <>
          {visit.callsEnabled && (
            <CallButtons token={token} kinds={visit.paid ? ["help"] : ["help", "checkout"]} waiting={visit.calls} />
          )}
          {visit.orders.length > 0 && (
            <section className="flex flex-col gap-3">
              <h2 className="text-xl font-semibold">{t("ordered")}</h2>
              <ul className="divide-y rounded-lg border">
                {visit.orders.flatMap((o) =>
                  o.items.map((i) => (
                    <li key={i.id} className="flex items-center gap-3 p-3">
                      <OrderItemText item={i} />
                    </li>
                  )),
                )}
              </ul>
              <Charges charges={visit.charges} />
              {visit.split && !visit.paid && <p className="text-right text-muted-foreground">{t("split")}</p>}
              {visit.linePay && !visit.paid && !visit.split && visit.charges.total > 0 && (
                <ActionForm action={payByLinePay.bind(null, token, visit.charges.total)} className="flex flex-col items-end gap-2">
                  <SubmitButton variant="outline">{t("linePay")}</SubmitButton>
                </ActionForm>
              )}
            </section>
          )}
          {visit.paid || visit.partlyPaid ? (
            <p className="text-muted-foreground">{t(visit.paid ? "paid" : "partlyPaid")}</p>
          ) : (
            <>
              {visit.orderingPause && (
                <Alert>
                  <AlertDescription>{t("paused", { time: visit.orderingPause.localTime })}</AlertDescription>
                </Alert>
              )}
              <Ordering
                menu={await getShopMenu(visit.brand.slug, visit.location.slug)}
                action={placeOrder.bind(null, token)}
                storageKey={`cart:${token}`}
              />
            </>
          )}
          {/* 同桌的人各自用手機點餐，要看得到彼此剛點的內容、價格與售完狀態。
              菜單在 visit 之後才讀取，所以版本只會比畫面舊：最多多讀一次，不會漏掉變動。 */}
          <RefreshEvery seconds={15} unless={{ version: pageVersion(visit.version), url: `/o/${token}/version` }} />
        </>
      )}
    </main>
  );
}
