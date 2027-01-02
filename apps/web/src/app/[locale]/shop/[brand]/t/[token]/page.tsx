import { getFormatter, getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { RefreshEvery } from "@/components/refresh-every";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { ClearCart } from "@/features/ordering/clear-cart";
import { takeoutCart } from "@/features/ordering/takeout-cart";
import { guestApi } from "@/lib/api/guest";
import { load } from "@/lib/api/load";
import { clockFormat } from "@/lib/date";
import { twd } from "@/lib/money";
import { details } from "@/lib/order-item";
import { titled } from "@/lib/page-title";

import { payTakeout } from "./actions";

// 網址本身就是憑證：不讓搜尋引擎收錄，也不把網址帶給外部網站。
export const generateMetadata = titled("Takeout.mine", { robots: { index: false }, referrer: "no-referrer" });

// 顧客自己的線上外帶：付款之前可以在這裡付款，成立之後看得到號碼與進度。
export default async function MyTakeoutPage({ params, searchParams }: PageProps<"/[locale]/shop/[brand]/t/[token]">) {
  const [{ token }, { failed }] = await Promise.all([params, searchParams]);
  const api = await guestApi();
  const [order, t, format] = await Promise.all([
    load(api.POST("/takeouts/lookup", { body: { token } })),
    getTranslations("Takeout"),
    getFormatter(),
  ]);
  const { status, location, timeZone } = order;
  const clock = (at: string) => format.dateTime(new Date(at), { ...clockFormat, timeZone });
  const pickup = format.dateTime(new Date(order.pickupAt), { ...clockFormat, timeZone, month: "long", day: "numeric", weekday: "short" });

  return (
    <main className="mx-auto flex w-full max-w-lg flex-1 flex-col gap-8 px-4 py-10">
      <header className="flex flex-col gap-2">
        <p className="text-muted-foreground">
          {order.brandName} {location.name}
        </p>
        {/* 狀態自己改變時，螢幕閱讀器才會唸。不能直接寫在 h1 上，那樣就不是標題了。 */}
        <div role="status" className="flex flex-col gap-2">
          <h1 className="text-3xl font-semibold tracking-tight">{t(`status.${status}`)}</h1>
          <p className="text-muted-foreground">
            {t(`statusHint.${status}`, { time: clock(order.heldUntil), total: format.number(order.total, twd), refunded: String(order.refunded) })}
          </p>
        </div>
      </header>

      {failed !== undefined && (status === "unpaid" || status === "expired") && (
        <Alert>
          <AlertDescription>{t("notCharged")}</AlertDescription>
        </Alert>
      )}

      {status === "shop_cancelled" && order.cancelReason && (
        <Alert>
          <AlertDescription>{t("cancelReason", { reason: order.cancelReason })}</AlertDescription>
        </Alert>
      )}

      <dl className="grid grid-cols-[auto_1fr] items-baseline gap-x-6 gap-y-2">
        {order.number !== undefined && (
          <>
            <dt className="text-muted-foreground">{t("number")}</dt>
            <dd className="text-4xl font-semibold tabular-nums">#{order.number}</dd>
          </>
        )}
        <dt className="text-muted-foreground">{t("pickupAt")}</dt>
        <dd className="text-lg font-medium">{pickup}</dd>
        <dt className="text-muted-foreground">{t("name")}</dt>
        <dd>{order.name}</dd>
      </dl>

      <section className="flex flex-col gap-3">
        <h2 className="text-xl font-semibold">{t("items")}</h2>
        <ul className="divide-y rounded-lg border">
          {order.items.map((item, index) => (
            <li key={index} className="flex items-center gap-3 p-3">
              <div className="mr-auto min-w-0">
                <p className="font-medium">
                  {item.name} × {item.quantity}
                </p>
                <p className="text-sm text-muted-foreground">{[...details(item), item.note].filter(Boolean).join("、")}</p>
              </div>
              <span className="text-sm tabular-nums">{format.number(item.unitPrice * item.quantity, twd)}</span>
            </li>
          ))}
        </ul>
        <p className="text-right font-semibold tabular-nums">{t("total", { total: format.number(order.total, twd) })}</p>
      </section>

      {status === "unpaid" && (
        <ActionForm action={payTakeout.bind(null, token, order.total)} className="flex flex-col gap-3">
          <SubmitButton size="lg">{t("pay")}</SubmitButton>
        </ActionForm>
      )}
      {(status === "unpaid" || status === "expired" || status === "shop_cancelled") && (
        <ButtonLink href={`/${location.slug}/takeout`} variant="outline">
          {t("startOver")}
        </ButtonLink>
      )}
      {order.number !== undefined && <ClearCart storageKey={takeoutCart(location.slug)} />}
      {status !== "picked_up" && !order.refunded && <RefreshEvery seconds={status === "paying" ? 5 : 15} />}
    </main>
  );
}
