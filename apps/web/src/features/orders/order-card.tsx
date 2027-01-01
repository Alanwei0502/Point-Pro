import { useFormatter, useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { QrDialog } from "@/components/qr-dialog";
import { Badge } from "@/components/ui/badge";
import { checkoutOrder, payOrderByLinePay, setOrderDiscount } from "@/features/checkout/actions";
import { Charges } from "@/features/checkout/charges";
import { CheckoutDialog } from "@/features/checkout/checkout-dialog";
import { DiscountDialog } from "@/features/checkout/discount-dialog";
import type { components } from "@/lib/api/schema";
import { dateIn, stampFormat } from "@/lib/date";
import { twd } from "@/lib/money";

import { cancelItem, reprintOrder, setItemServed } from "./actions";
import { OrderItemText } from "./order-item-text";

type Props = {
  brand: string;
  location: string;
  timeZone: string;
  order: components["schemas"]["Order"];
  // 有設定廚房單的出單機，可以補印。
  reprintable?: boolean;
  // 外帶訂單可以用 LINE Pay。內用由顧客在自己的點餐頁付款。
  linePay?: boolean;
  // 外帶訂單可以選用的折扣。內用的折扣是整組來客一起算，不在單張訂單上。
  discounts?: components["schemas"]["Discount"][];
  // 外帶結帳時可以選用的自訂付款方式，內用的在來客頁結帳。
  customMethods?: components["schemas"]["CustomPaymentMethod"][];
  // 外帶結帳時可以印明細。
  receipt?: boolean;
  // 拆帳付了一部分，不能再取消品項。
  locked?: boolean;
};

// 門市裝置上的一張訂單：上菜、取消品項，外帶的還可以直接結帳。
export function OrderCard({ brand, location, timeZone, order, reprintable, linePay, discounts = [], customMethods = [], receipt, locked }: Props) {
  const t = useTranslations("Orders");
  const pay = useTranslations("Checkout");
  const format = useFormatter();
  const where = order.customerName ? t("takeout", { name: order.customerName }) : order.tables.join("、");

  const today = dateIn(new Date().toISOString(), timeZone);
  const { charges } = order; // 只有外帶才有

  return (
    <article className="rounded-lg border">
      <header className="flex flex-wrap items-baseline gap-x-3 border-b p-3">
        <h2 className="text-lg font-semibold">#{order.number}</h2>
        {where && <span className="font-medium">{where}</span>}
        <span className="ml-auto text-sm text-muted-foreground">
          {format.dateTime(new Date(order.createdAt), stampFormat(order.createdAt, today, timeZone))} · {order.placedBy ?? t("byGuest")}
        </span>
        {reprintable && (
          <ActionForm action={reprintOrder.bind(null, brand, location, order.id)} successMessage={t("reprinted")}>
            <SubmitButton variant="ghost" size="sm" aria-label={t("reprintOf", { number: order.number })}>
              {t("reprint")}
            </SubmitButton>
          </ActionForm>
        )}
      </header>
      <ul className="divide-y">
        {order.items.map((item) => {
          const remaining = item.quantity - item.cancelledQuantity - item.servedQuantity;
          const serve = (quantity: number) =>
            setItemServed.bind(null, brand, location, item.id, {
              version: item.version,
              servedQuantity: item.servedQuantity + quantity,
            });
          return (
            <li key={item.id} className="flex flex-wrap items-center gap-2 p-3">
              <OrderItemText item={item} />
              {/* 改錯的放左邊，上菜放右邊：忙的時候不會按到隔壁。 */}
              <div className="flex w-full items-center gap-1">
                {remaining > 0 && !order.paid && !locked && (
                  <FormDialog
                    trigger={t("cancel")}
                    triggerProps={{ variant: "ghost", size: "sm", className: "text-muted-foreground" }}
                    subject={item.name}
                    title={t("cancelOf", { name: item.name })}
                    submit={t("cancel")}
                    submitProps={{ variant: "destructive" }}
                    action={cancelItem.bind(null, brand, location, item.id, item.version)}
                  >
                    <Field
                      name="quantity"
                      label={t("cancelQuantity")}
                      type="number"
                      min={1}
                      max={remaining}
                      defaultValue={remaining}
                      required
                    />
                  </FormDialog>
                )}
                {item.servedQuantity > 0 && (
                  <ActionForm action={serve(-1)}>
                    <SubmitButton variant="ghost" size="sm" aria-label={t("undoOf", { name: item.name })}>
                      {t("undo")}
                    </SubmitButton>
                  </ActionForm>
                )}
                {remaining > 0 && (
                  <div className="ml-auto flex gap-2">
                    {remaining > 1 && (
                      <ActionForm action={serve(1)}>
                        <SubmitButton variant="outline" aria-label={t("serveOneOf", { name: item.name })}>
                          {t("serveOne")}
                        </SubmitButton>
                      </ActionForm>
                    )}
                    <ActionForm action={serve(remaining)}>
                      <SubmitButton className="min-w-16" aria-label={t("serveOf", { name: item.name })}>
                        {t("serve")}
                      </SubmitButton>
                    </ActionForm>
                  </div>
                )}
              </div>
            </li>
          );
        })}
      </ul>
      {charges && (
        <footer className="flex flex-wrap items-center justify-end gap-2 border-t p-3">
          {charges.discount && (
            <div className="w-full">
              <Charges charges={charges} />
            </div>
          )}
          {order.paid ? (
            <Badge variant="secondary">{t("paid")}</Badge>
          ) : (
            charges.subtotal > 0 && (
              <>
                <DiscountDialog
                  discounts={discounts}
                  applied={charges.discount}
                  where={where}
                  action={setOrderDiscount.bind(null, brand, location, order.id)}
                />
                {linePay && charges.total > 0 && (
                  <QrDialog
                    key={`line-pay-${charges.total}`}
                    trigger={pay("linePay")}
                    title={pay("linePayTitle", { total: format.number(charges.total, twd) })}
                    hint={pay("linePayHint")}
                    action={payOrderByLinePay.bind(null, brand, location, order.id, charges.total)}
                  />
                )}
                <CheckoutDialog
                  key={charges.total}
                  where={where}
                  total={charges.total}
                  customMethods={customMethods}
                  receipt={receipt}
                  triggerProps={{ variant: "outline" }}
                  action={checkoutOrder.bind(null, brand, location, order.id)}
                />
              </>
            )
          )}
        </footer>
      )}
    </article>
  );
}
