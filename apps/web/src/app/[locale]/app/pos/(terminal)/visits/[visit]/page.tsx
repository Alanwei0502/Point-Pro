import { getFormatter, getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { FormDialog } from "@/components/forms/form-dialog";
import { QrDialog } from "@/components/qr-dialog";
import { Badge } from "@/components/ui/badge";
import { WaitingCalls } from "@/features/calls/waiting-calls";
import { checkoutVisit, leaveUnpaid, setVisitDiscount, splitBill } from "@/features/checkout/actions";
import { ApprovalFields } from "@/features/checkout/approval-fields";
import { Charges } from "@/features/checkout/charges";
import { CheckoutDialog } from "@/features/checkout/checkout-dialog";
import { DiscountDialog } from "@/features/checkout/discount-dialog";
import { Shares } from "@/features/checkout/shares";
import { SplitDialog } from "@/features/checkout/split-dialog";
import { OrderCard } from "@/features/orders/order-card";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { clockFormat } from "@/lib/date";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";
import { dishes, remaining } from "@/lib/order-item";
import { getTerminal } from "@/lib/pos";
import { splitLines, unpaidTotal } from "@/lib/split";

import { createOrderLink, endVisit, printOrderLink } from "../../actions";

export const generateMetadata = titled("Visit.title");

export default async function VisitPage({ params }: PageProps<"/[locale]/app/pos/visits/[visit]">) {
  const [{ brand, location, receiptPrinting, qrPrinting }, { visit: id }] = await Promise.all([getTerminal(), params]);
  const api = await apiVia("operator");
  const [visit, discounts, customMethods, t, format] = await Promise.all([
    load(
      api.GET("/brands/{brand}/locations/{location}/visits/{visit}", {
        params: { path: { brand: brand.slug, location: location.slug, visit: id } },
      }),
      "/pos",
    ),
    load(
      api.GET("/brands/{brand}/locations/{location}/discounts", {
        params: { path: { brand: brand.slug, location: location.slug } },
      }),
      "/pos",
    ),
    load(
      api.GET("/brands/{brand}/locations/{location}/payment-methods", {
        params: { path: { brand: brand.slug, location: location.slug } },
      }),
      "/pos",
    ),
    getTranslations(),
    getFormatter(),
  ]);
  const unserved = visit.orders
    .flatMap((o) => o.items.flatMap(dishes))
    .reduce((sum, d) => sum + remaining(d), 0);
  // 下一步最可能做的事用最顯眼的按鈕：先點餐，再結帳，最後離席。
  const next = visit.canCheckout ? "checkout" : visit.paid ? "end" : "order";
  const where = visit.tables.join("、");
  const lines = splitLines(visit.orders);
  const split = visit.shares.length > 0;
  // 拆帳付了一部分：不能再點餐、取消品項或改折扣，也還不能離席。
  const partlyPaid = !visit.paid && visit.shares.some((s) => s.paid);
  const unpaid = unpaidTotal(visit);
  const checkout = visit.canCheckout && !split && (
    <CheckoutDialog
      where={where}
      triggerProps={{ size: "lg" }}
      key={visit.charges.total}
      total={visit.charges.total}
      customMethods={customMethods}
      receipt={receiptPrinting}
      action={checkoutVisit.bind(null, brand.slug, location.slug, id)}
    />
  );
  const splitting = visit.canCheckout && !split && visit.charges.total > 1 && (
    <SplitDialog
      key={`split-${visit.charges.total}-${lines.map((l) => l.id + l.quantity).join()}`}
      where={where}
      total={visit.charges.total}
      people={visit.partySize}
      lines={lines}
      adjusted={visit.charges.total !== visit.charges.subtotal}
      action={splitBill.bind(null, brand.slug, location.slug, id)}
    />
  );
  const seatedAt = format.dateTime(new Date(visit.seatedAt), { ...clockFormat, timeZone: visit.timeZone });

  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-8">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <header>
          <h1 className="text-2xl font-semibold tracking-tight">{where}</h1>
          <p className="text-muted-foreground">
            {[visit.guestName, t("Floor.people", { count: visit.partySize }), t("Floor.since", { at: seatedAt })]
              .filter(Boolean)
              .join(" · ")}
          </p>
        </header>
        {visit.leftAt ? (
          <div className="flex items-center gap-3">
            <p>{t("Visit.left")}</p>
            {splitting}
            {checkout}
          </div>
        ) : (
          <div className="flex flex-wrap gap-2">
            {!visit.paid && !partlyPaid && (
              <>
                <QrDialog
                  trigger={t("Visit.qr")}
                  title={t("Visit.qrTitle")}
                  hint={t("Visit.qrHint")}
                  action={createOrderLink.bind(null, brand.slug, location.slug, id)}
                />
                {qrPrinting && (
                  <ActionForm
                    action={printOrderLink.bind(null, brand.slug, location.slug, id)}
                    successMessage={t("Visit.qrSent")}
                  >
                    <SubmitButton variant="outline">{t("Visit.qrPrint")}</SubmitButton>
                  </ActionForm>
                )}
                <ButtonLink href={`/pos/visits/${id}/order`} variant={next === "order" ? "default" : "outline"} size="lg">
                  {t("Visit.order")}
                </ButtonLink>
              </>
            )}
            <ButtonLink href={`/pos/visits/${id}/tables`} variant="outline" size="lg">
              {t("Visit.move")}
            </ButtonLink>
            {splitting}
            {checkout || (!visit.canCheckout && (
              <FormDialog
                trigger={t("Visit.end")}
                triggerProps={{ size: "lg", variant: next === "end" ? "default" : "outline" }}
                title={t("Visit.end")}
                submit={t("Visit.end")}
                action={endVisit.bind(null, brand.slug, location.slug, id)}
              >
                <p className="text-sm">{t("Visit.endConfirm")}</p>
                {unserved > 0 && <p className="text-sm font-medium">{t("Visit.endUnserved", { count: unserved })}</p>}
              </FormDialog>
            ))}
          </div>
        )}
      </div>

      <WaitingCalls
        brand={brand.slug}
        location={location.slug}
        calls={visit.calls.map((c) => ({ ...c, visitId: id, tables: visit.tables }))}
        now={new Date().getTime()}
      />
      {split && (
        <Shares
          brand={brand.slug}
          location={location.slug}
          visit={visit}
          where={where}
          lines={lines}
          customMethods={customMethods}
          receipt={receiptPrinting}
        />
      )}
      {visit.orders.length === 0 && <p className="text-muted-foreground">{t("Visit.noOrders")}</p>}
      {visit.orders.map((o) => (
        <OrderCard key={o.id} brand={brand.slug} location={location.slug} timeZone={visit.timeZone} order={o} locked={partlyPaid} />
      ))}
      {visit.orders.length > 0 && (
        <div className="flex flex-col items-end gap-3">
          <Charges charges={visit.charges}>{visit.paid && <Badge variant="secondary">{t("Floor.paid")}</Badge>}</Charges>
          {visit.canCheckout && !partlyPaid && (
            <DiscountDialog
              discounts={discounts}
              applied={visit.charges.discount}
              where={where}
              action={setVisitDiscount.bind(null, brand.slug, location.slug, id)}
            />
          )}
        </div>
      )}
      {visit.canCheckout && !visit.leftAt && unpaid > 0 && (
        <div className="self-end">
          <FormDialog
            trigger={t("Visit.leaveUnpaid")}
            triggerProps={{ variant: "ghost", size: "sm" }}
            title={t("Visit.leaveUnpaid")}
            submit={t("Visit.leaveUnpaid")}
            submitProps={{ variant: "destructive" }}
            action={leaveUnpaid.bind(null, brand.slug, location.slug, id)}
          >
            <p className="text-sm">{t("Visit.leaveUnpaidConfirm", { total: format.number(unpaid, twd) })}</p>
            <ApprovalFields />
          </FormDialog>
        </div>
      )}
    </div>
  );
}
