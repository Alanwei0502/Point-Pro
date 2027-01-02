import { cn } from "cn";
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
import { cookFrom, headerColors, urgency, waitedMinutes } from "@/lib/kitchen";
import { twd } from "@/lib/money";
import { cancellable, type Dish, dishes, remaining } from "@/lib/order-item";

import { cancelItem, cancelTakeout, pickUpOrder, reprintOrder, setItemServed } from "./actions";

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
  // 給了就寫出等多久，太久的變色。來客頁的訂單是一組客人的，不用。
  now?: number;
  // 拆帳付了一部分，不能再取消品項。
  locked?: boolean;
};

// 門市裝置上的一張訂單：上菜、取消品項，外帶的還可以直接結帳。
export function OrderCard({ brand, location, timeZone, order, reprintable, linePay, discounts = [], customMethods = [], receipt, now, locked }: Props) {
  const t = useTranslations("Orders");
  const kitchen = useTranslations("Kitchen");
  const pay = useTranslations("Checkout");
  const format = useFormatter();
  const where = order.customerName ? t("takeout", { name: order.customerName }) : order.tables.join("、");
  const number = `#${order.number}`;

  const today = dateIn(new Date().toISOString(), timeZone);
  const stamp = (at: string) => format.dateTime(new Date(at), stampFormat(at, today, timeZone));
  const { charges } = order; // 只有外帶才有
  const started = order.items.flatMap(dishes).some((d) => d.servedQuantity > 0);
  const cooked = order.items.flatMap(dishes).every((d) => remaining(d) === 0);
  // 都上完了、還沒到該開始做的時間，就不用催。
  const since = cookFrom(order);
  const minutes = now !== undefined && !cooked && Date.parse(since) <= now ? waitedMinutes(since, now) : undefined;

  return (
    <article className="@container overflow-hidden rounded-xl border-2 bg-background">
      <header className={cn("flex items-center gap-2 py-1 pr-1 pl-3", headerColors[urgency(minutes ?? 0)])}>
        <div className="min-w-0 flex-1">
          <h2 className="truncate text-[1.75rem]/8 font-bold">{where || number}</h2>
          <p className="text-base/5 font-medium text-pretty">
            {where && (
              <>
                <span>{number}</span> ·{" "}
              </>
            )}
            {stamp(order.createdAt)} · {order.placedBy ?? t("byGuest")}
          </p>
          {order.online && (
            <p className="text-lg/6 font-semibold text-pretty">
              {t("pickup", { time: stamp(order.online.pickupAt), phone: order.online.phone })}
            </p>
          )}
        </div>
        {minutes !== undefined && (
          <p className="shrink-0 text-2xl font-bold tabular-nums">
            {minutes === 0 ? kitchen("justNow") : kitchen("waited", { minutes })}
          </p>
        )}
        {reprintable && (
          <ActionForm action={reprintOrder.bind(null, brand, location, order.id)} successMessage={t("reprinted")}>
            <SubmitButton variant="outline" className="text-foreground" aria-label={t("reprintOf", { number: order.number })}>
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
              submitProps={{ size: "lg", variant: "destructive" }}
              action={cancelItem.bind(null, brand, location, item.id, item.version)}
            >
              <Field name="quantity" label={t("cancelQuantity")} type="number" min={1} max={left} defaultValue={left} required />
            </FormDialog>
          );
          // 待出餐只看要上什麼，每一道的價錢在來客頁看。
          const price = now === undefined && format.number(item.unitPrice * (item.quantity - item.cancelledQuantity), twd);
          if (item.parts.length === 0) {
            return (
              <li key={item.id}>
                <DishRow brand={brand} location={location} dish={item} price={price} cancel={cancel} />
              </li>
            );
          }
          // 套餐：整份一起取消，裡面一道一道上菜。左邊的線標出套餐有哪幾道。
          return (
            <li key={item.id} className="border-l-4 border-l-muted-foreground">
              <div className="flex flex-wrap items-center gap-x-2 bg-muted px-3 py-0.5">
                <DishName dish={item} className="text-lg/7 font-medium" />
                <div className="ml-auto flex items-center gap-2">
                  <Progress dish={item} />
                  {price && <span className="text-lg tabular-nums">{price}</span>}
                  {cancel}
                </div>
              </div>
              <ul aria-label={t("partsOf", { name: item.name })} className="divide-y">
                {item.parts.map((part) => (
                  <li key={part.id}>
                    <DishRow brand={brand} location={location} dish={{ ...part, note: "" }} inSet />
                  </li>
                ))}
              </ul>
            </li>
          );
        })}
      </ul>
      {charges && (
        <footer className="flex flex-wrap items-center justify-end gap-1 border-t-2 p-1">
          <div className="mr-auto pl-2">
            <Charges charges={charges}>{order.paid && <Badge variant="secondary">{t("paid")}</Badge>}</Charges>
          </div>
          {order.online && !started && (
            <FormDialog
              trigger={t("cancelTakeout")}
              triggerProps={{ variant: "ghost", size: "sm", className: "text-muted-foreground" }}
              subject={where}
              title={t("cancelTakeoutOf", { name: where, total: format.number(charges.total, twd) })}
              submit={t("cancelTakeoutSubmit")}
              submitProps={{ size: "lg", variant: "destructive" }}
              action={cancelTakeout.bind(null, brand, location, order.id)}
            >
              <p className="text-lg text-muted-foreground">{t("cancelTakeoutHint")}</p>
              <Field name="reason" label={t("cancelReason")} maxLength={100} />
            </FormDialog>
          )}
          {!order.paid && charges.subtotal > 0 && (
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
                // 還有餐沒上時，先做的是上菜。
                triggerProps={{ variant: cooked ? "default" : "outline", className: "text-xl font-semibold" }}
                action={checkoutOrder.bind(null, brand, location, order.id)}
              />
            </>
          )}
          {order.awaitingPickup && cooked && (
            <ActionForm action={pickUpOrder.bind(null, brand, location, order.id)}>
              <SubmitButton className="text-xl font-semibold" aria-label={t("pickedUpOf", { name: where })}>
                {t("pickedUp")}
              </SubmitButton>
            </ActionForm>
          )}
        </footer>
      )}
    </article>
  );
}

type Row = Omit<Dish, "set">;

// 一道菜：份數、名稱，右邊是上菜。改錯的與只上一份的在下一排，寬的畫面排在同一排。
function DishRow({
  brand,
  location,
  dish,
  price,
  cancel,
  inSet = false,
}: {
  brand: string;
  location: string;
  dish: Row;
  price?: string | false;
  cancel?: ReactNode;
  inSet?: boolean; // 套餐裡的一道
}) {
  const t = useTranslations("Orders");
  const left = remaining(dish);
  const serve = (quantity: number) =>
    setItemServed.bind(null, brand, location, dish.id, { version: dish.version, servedQuantity: dish.servedQuantity + quantity });
  const serveOne = left > 1 && (
    <ActionForm action={serve(1)}>
      <SubmitButton variant="outline" aria-label={t("serveOneOf", { name: dish.name })}>
        {t("serveOne")}
      </SubmitButton>
    </ActionForm>
  );
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 py-1 pr-1 pl-3 @2xl:grid-cols-[minmax(0,1fr)_auto_auto]">
      <DishName dish={dish} className="text-xl/7 font-semibold" />
      {left > 0 && (
        <ActionForm action={serve(left)} className="@2xl:order-last">
          <SubmitButton className="w-20 text-xl font-semibold" aria-label={t("serveOf", { name: dish.name })}>
            {t("serve")}
          </SubmitButton>
        </ActionForm>
      )}
      {/* 上完的沒有上菜按鈕，直接接在同一排。 */}
      <div className={cn("flex items-center gap-1 empty:hidden", left > 0 && "col-span-full pl-11 @2xl:col-span-1 @2xl:pl-0")}>
        <Progress dish={dish} inSet={inSet} />
        {price && <span className={cn("px-1 text-lg tabular-nums @2xl:order-last @2xl:mr-0", left > 0 && "mr-auto")}>{price}</span>}
        {dish.servedQuantity > 0 && (
          <ActionForm action={serve(-1)}>
            <SubmitButton variant="ghost" size="sm" className="text-muted-foreground" aria-label={t("undoOf", { name: dish.name })}>
              {t("undo")}
            </SubmitButton>
          </ActionForm>
        )}
        {cancel}
        {serveOne && <div className="ml-auto">{serveOne}</div>}
      </div>
    </div>
  );
}

// 份數與名稱。做法和備註不同於一般，用紅字；上完的變淡，才看得出還剩哪些。
function DishName({ dish, className }: { dish: Row; className: string }) {
  const ordered = dish.quantity - dish.cancelledQuantity;
  const done = remaining(dish) === 0;
  const notes = [...dish.options.map((o) => o.name), dish.note].filter(Boolean).join("、");
  return (
    <div className={cn("flex min-w-0 items-center gap-2", done && "text-muted-foreground")}>
      <span className="w-9 shrink-0 text-3xl font-bold tabular-nums">{ordered || dish.quantity}</span>
      <div className="min-w-0 text-pretty">
        <p className={cn(className, ordered === 0 && "line-through")}>{dish.name}</p>
        {notes && <p className={cn("text-lg/6", !done && "font-medium text-red-700 dark:text-red-400")}>{notes}</p>}
      </div>
    </div>
  );
}

// 只在和點的時候不同時才寫：上了幾份、取消了幾份。套餐是整份取消，寫在套餐那一行就好。
function Progress({ dish, inSet = false }: { dish: Row; inSet?: boolean }) {
  const t = useTranslations("Orders");
  const ordered = dish.quantity - dish.cancelledQuantity;
  return (
    <>
      {dish.cancelledQuantity > 0 && !inSet && <Badge variant="destructive">{t("cancelled", { count: dish.cancelledQuantity })}</Badge>}
      {dish.servedQuantity > 0 && (
        <Badge variant={dish.servedQuantity === ordered ? "secondary" : "default"}>
          {t("served", { served: dish.servedQuantity, ordered })}
        </Badge>
      )}
    </>
  );
}
