import { useFormatter, useTranslations } from "next-intl";
import type { ReactNode } from "react";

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
import { cancellable, type Dish, dishes, remaining } from "@/lib/order-item";

import { cancelItem, cancelTakeout, pickUpOrder, reprintOrder, setItemServed } from "./actions";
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
  const started = order.items.flatMap(dishes).some((d) => d.servedQuantity > 0);
  const cooked = order.items.flatMap(dishes).every((d) => remaining(d) === 0);

  return (
    <article className="rounded-lg border">
      <header className="flex flex-wrap items-baseline gap-x-3 border-b p-3">
        <h2 className="text-lg font-semibold">#{order.number}</h2>
        {where && <span className="font-medium">{where}</span>}
        {order.online && (
          <span className="font-medium">
            {t("pickup", {
              time: format.dateTime(new Date(order.online.pickupAt), stampFormat(order.online.pickupAt, today, timeZone)),
              phone: order.online.phone,
            })}
          </span>
        )}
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
          const left = cancellable(item);
          const cancel = left > 0 && !order.paid && !locked && (
            <FormDialog
              trigger={t("cancel")}
              triggerProps={{ variant: "ghost", size: "sm", className: "text-muted-foreground" }}
              subject={item.name}
              title={t("cancelOf", { name: item.name })}
              submit={t("cancel")}
              submitProps={{ variant: "destructive" }}
              action={cancelItem.bind(null, brand, location, item.id, item.version)}
            >
              <Field name="quantity" label={t("cancelQuantity")} type="number" min={1} max={left} defaultValue={left} required />
            </FormDialog>
          );
          if (item.parts.length === 0) {
            return (
              <li key={item.id} className="flex flex-wrap items-center gap-2 p-3">
                <OrderItemText item={item} />
                <ServeButtons brand={brand} location={location} dish={item} cancel={cancel} />
              </li>
            );
          }
          // 套餐：整份一起取消，裡面一道一道上菜。
          return (
            <li key={item.id} className="flex flex-wrap items-center gap-2 p-3">
              <OrderItemText item={{ ...item, parts: [] }} />
              {cancel && <div className="w-full">{cancel}</div>}
              <ul aria-label={t("partsOf", { name: item.name })} className="flex w-full flex-col gap-3 border-l-2 pl-3">
                {item.parts.map((part) => {
                  const ordered = part.quantity - part.cancelledQuantity;
                  return (
                    <li key={part.id} className="flex flex-wrap items-center gap-2">
                      <div className="mr-auto min-w-0">
                        <p className={ordered === 0 ? "text-muted-foreground line-through" : "font-medium"}>
                          {part.name} × {ordered || part.quantity}
                        </p>
                        <p className="text-sm text-muted-foreground">{part.options.map((o) => o.name).join("、")}</p>
                      </div>
                      {ordered > 0 && (
                        <Badge variant={part.servedQuantity === ordered ? "secondary" : "default"}>
                          {t("served", { served: part.servedQuantity, ordered })}
                        </Badge>
                      )}
                      <ServeButtons brand={brand} location={location} dish={part} />
                    </li>
                  );
                })}
              </ul>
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
          {order.online && !started && (
            <div className="mr-auto">
              <FormDialog
                trigger={t("cancelTakeout")}
                triggerProps={{ variant: "ghost", size: "sm", className: "text-muted-foreground" }}
                subject={where}
                title={t("cancelTakeoutOf", { name: where, total: format.number(charges.total, twd) })}
                submit={t("cancelTakeoutSubmit")}
                submitProps={{ variant: "destructive" }}
                action={cancelTakeout.bind(null, brand, location, order.id)}
              >
                <p className="text-sm text-muted-foreground">{t("cancelTakeoutHint")}</p>
                <Field name="reason" label={t("cancelReason")} maxLength={100} />
              </FormDialog>
            </div>
          )}
          {order.awaitingPickup && cooked && (
            <ActionForm action={pickUpOrder.bind(null, brand, location, order.id)} className="order-last">
              <SubmitButton aria-label={t("pickedUpOf", { name: where })}>{t("pickedUp")}</SubmitButton>
            </ActionForm>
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

// 改錯的放左邊，上菜放右邊：忙的時候不會按到隔壁。
function ServeButtons({
  brand,
  location,
  dish,
  cancel,
}: {
  brand: string;
  location: string;
  dish: Omit<Dish, "note">;
  cancel?: ReactNode;
}) {
  const t = useTranslations("Orders");
  const left = remaining(dish);
  const serve = (quantity: number) =>
    setItemServed.bind(null, brand, location, dish.id, { version: dish.version, servedQuantity: dish.servedQuantity + quantity });
  return (
    <div className="flex w-full items-center gap-1">
      {cancel}
      {dish.servedQuantity > 0 && (
        <ActionForm action={serve(-1)}>
          <SubmitButton variant="ghost" size="sm" aria-label={t("undoOf", { name: dish.name })}>
            {t("undo")}
          </SubmitButton>
        </ActionForm>
      )}
      {left > 0 && (
        <div className="ml-auto flex gap-2">
          {left > 1 && (
            <ActionForm action={serve(1)}>
              <SubmitButton variant="outline" aria-label={t("serveOneOf", { name: dish.name })}>
                {t("serveOne")}
              </SubmitButton>
            </ActionForm>
          )}
          <ActionForm action={serve(left)}>
            <SubmitButton className="min-w-16" aria-label={t("serveOf", { name: dish.name })}>
              {t("serve")}
            </SubmitButton>
          </ActionForm>
        </div>
      )}
    </div>
  );
}
