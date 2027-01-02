import { cn } from "cn";
import { ChevronUp } from "lucide-react";
import { useFormatter, useTranslations } from "next-intl";
import { type ComponentProps, type ReactNode, useId, useState } from "react";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { Cart, priceCart } from "@/lib/cart";
import { twd } from "@/lib/money";

import { Quantity } from "./quantity";

// 購物車。空間夠寬時固定在菜單右側，內容再多也不會蓋住菜單；
// 不夠寬時（手機、直拿的平板）收成底部的一條，點開才看得到內容。
export function CartPanel({
  title,
  cart,
  priced: { lines, total, orderable },
  action,
  prepay = false,
  onPlaced,
  onQuantity,
  onEdit,
  children,
}: {
  title: string;
  cart: Cart;
  priced: ReturnType<typeof priceCart>;
  action: ComponentProps<typeof ActionForm>["action"];
  prepay?: boolean;
  onPlaced: () => void;
  onQuantity: (index: number, quantity: number) => void;
  onEdit: (index: number) => void;
  children?: ReactNode;
}) {
  const t = useTranslations("Ordering");
  const format = useFormatter();
  const listId = useId();
  const [opened, setOpened] = useState(false);

  const empty = lines.length === 0;
  const pricesChanged = lines.some((l) => l.previousPrice !== undefined);
  // 有餐點改價或不能點了，一定要看得到是哪一道。
  const expanded = opened || pricesChanged || lines.some((l) => !l.orderable);
  // 必填的欄位藏起來時不能送出，瀏覽器也沒辦法指出漏了哪一個，所以先打開。
  const nextStep = prepay && !expanded;
  const count = t("cartCount", { count: lines.reduce((sum, l) => sum + l.quantity, 0) });

  return (
    <section
      aria-label={t("cart")}
      className={cn(
        "sticky bottom-0 z-10 -mx-[var(--page-x,1rem)] flex flex-col gap-3 border-t bg-background px-[var(--page-x,1rem)] pt-2 pb-[max(0.75rem,env(safe-area-inset-bottom))]",
        prepay && "max-h-[90dvh] overflow-y-auto",
        "@4xl:top-[calc(var(--sticky-top,0px)+1rem)] @4xl:bottom-auto @4xl:mx-0 @4xl:max-h-[calc(100dvh-var(--sticky-top,0px)-6rem)] @4xl:rounded-xl @4xl:border @4xl:p-4",
        "pos:gap-2 pos:@4xl:top-[calc(var(--sticky-top,0px)+0.5rem)] pos:@4xl:max-h-[calc(100dvh-var(--sticky-top,0px)-1rem)] pos:@4xl:border-2 pos:@4xl:p-3",
        empty && "hidden @4xl:flex",
      )}
    >
      <button
        type="button"
        aria-expanded={expanded}
        aria-controls={listId}
        aria-label={t("showCart")}
        onClick={() => setOpened(!expanded)}
        className="flex min-h-11 items-center gap-2 rounded-md text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50 @4xl:hidden"
      >
        <span className="font-semibold pos:text-2xl pos:font-bold">{title}</span>
        <span className="text-muted-foreground pos:text-xl">{count}</span>
        <ChevronUp aria-hidden className={cn("ml-auto size-5 transition-transform", expanded && "rotate-180")} />
      </button>
      <h2 className="hidden items-baseline justify-between text-lg font-semibold pos:text-2xl pos:font-bold @4xl:flex">
        {title}
        {!empty && <span className="text-sm font-normal text-muted-foreground pos:text-xl">{count}</span>}
      </h2>

      {empty && <p className="text-sm text-muted-foreground pos:text-lg">{t("cartEmpty")}</p>}
      <ul
        id={listId}
        className={cn(
          "max-h-[45dvh] divide-y overflow-y-auto @4xl:block @4xl:max-h-none @4xl:min-h-0 @4xl:flex-1",
          !expanded && "hidden",
        )}
      >
        {lines.map((l, index) => {
          const name = l.name ?? t("removed");
          return (
            <li key={index} className="flex flex-wrap items-center gap-x-2 py-2 pos:py-1">
              <button
                type="button"
                disabled={!l.name}
                aria-label={t("edit", { name })}
                onClick={() => onEdit(index)}
                className="min-h-11 min-w-0 flex-1 basis-32 rounded-md pos:basis-28 text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
              >
                <span className="block font-medium pos:text-xl/6 pos:font-semibold">
                  {name} {!l.orderable && <Badge variant="destructive">{t("unavailable")}</Badge>}
                </span>
                <span className="block text-sm text-muted-foreground pos:text-lg/6">
                  {[...l.options, l.note].filter(Boolean).join("、")}
                </span>
                {l.previousPrice !== undefined && (
                  <span className="block text-sm text-destructive pos:text-lg/6">
                    {t("priceWas", { price: format.number(l.previousPrice, twd) })}
                  </span>
                )}
              </button>
              <span className="text-sm tabular-nums pos:text-lg">{format.number(l.subtotal, twd)}</span>
              <Quantity value={l.quantity} label={name} onChange={(quantity) => onQuantity(index, quantity)} />
            </li>
          );
        })}
      </ul>

      {/* 內容出現時螢幕閱讀器才會唸，所以外層一直都在。 */}
      <div role="status" className={pricesChanged ? "text-sm font-medium text-destructive pos:text-lg" : "sr-only"}>
        {pricesChanged && t("pricesChanged")}
      </div>
      <ActionForm
        action={action}
        onSuccess={() => {
          setOpened(false);
          onPlaced();
        }}
        // 先付款的還有取餐時間等欄位，改了就是另一張，所以識別碼不能只跟著購物車。
        withRequestId={prepay}
        className={cn("flex flex-col gap-3", nextStep && "hidden @4xl:flex")}
      >
        {children}
        {!prepay && <input type="hidden" name="requestId" value={cart.requestId} />}
        <input type="hidden" name="items" value={JSON.stringify(cart.lines)} />
        <input type="hidden" name="total" value={total} />
        <SubmitButton size="lg" disabled={!orderable} className="text-base pos:h-16 pos:text-2xl pos:font-semibold">
          {t(prepay ? "submitAndPay" : "submit", { total: format.number(total, twd) })}
        </SubmitButton>
      </ActionForm>
      {nextStep && (
        <Button size="lg" className="text-base pos:h-16 pos:text-2xl @4xl:hidden" onClick={() => setOpened(true)}>
          {t("next", { total: format.number(total, twd) })}
        </Button>
      )}
    </section>
  );
}
