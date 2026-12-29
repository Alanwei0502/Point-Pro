"use client";

import { useFormatter, useTranslations } from "next-intl";
import { type ComponentProps, type ReactNode, useState } from "react";

import { CategoryNav, categoryAnchor } from "@/components/category-nav";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { MenuImage } from "@/components/menu-image";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { components } from "@/lib/api/schema";
import {
  addLine,
  type CartLine,
  isComplete,
  MAX_QUANTITY,
  type MenuItem,
  priceCart,
  toggleOption,
  unitPrice,
} from "@/lib/cart";
import { twd } from "@/lib/money";

import { useCart } from "./use-cart";

type Props = {
  menu: components["schemas"]["ShopMenu"];
  action: ComponentProps<typeof ActionForm>["action"];
  // 送出時一起填寫的欄位，例如外帶的取餐稱呼。
  children?: ReactNode;
  // 有給的話，重新整理頁面後購物車還在。門市裝置不給：上一位客人沒點完的內容不能留給下一位。
  storageKey?: string;
};

// 菜單與購物車。顧客掃 QR code 點餐與成員代點共用，差別只在 action。
export function Ordering({ menu, action, children, storageKey }: Props) {
  const t = useTranslations("Ordering");
  const shop = useTranslations("Shop");
  const format = useFormatter();
  const [cart, setLines] = useCart(storageKey);
  const [choosing, setChoosing] = useState<MenuItem>();
  const [notice, setNotice] = useState("");

  const soldOut = new Set(menu.soldOutItemIds);
  const items = new Map(menu.categories.flatMap((c) => c.items).map((i) => [i.id, i]));
  const { lines, total, orderable } = priceCart(cart.lines, items, soldOut);
  const setQuantity = (index: number, quantity: number) => {
    setNotice("");
    setLines(
      quantity < 1
        ? cart.lines.filter((_, i) => i !== index)
        : cart.lines.map((l, i) => (i === index ? { ...l, quantity: Math.min(MAX_QUANTITY, quantity) } : l)),
    );
  };

  return (
    <div className="flex flex-col gap-8">
      {menu.categories.length === 0 && <p className="text-muted-foreground">{shop("emptyMenu")}</p>}
      <CategoryNav categories={menu.categories} />
      {menu.categories.map((c) => (
        <section key={c.id} {...categoryAnchor(c)}>
          <h2 className="text-xl font-semibold">{c.name}</h2>
          <ul className="grid gap-3 sm:grid-cols-2">
            {c.items.map((item) => (
              <li key={item.id}>
                <button
                  type="button"
                  disabled={soldOut.has(item.id)}
                  onClick={() => setChoosing(item)}
                  className="flex h-full w-full gap-3 rounded-lg border p-3 text-left outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-60 disabled:hover:bg-transparent"
                >
                  <MenuImage src={item.imageUrl} className="size-20" />
                  <span className="flex min-w-0 flex-col gap-1">
                    <span className="font-medium">
                      {item.name} {soldOut.has(item.id) && <Badge variant="secondary">{shop("soldOut")}</Badge>}
                    </span>
                    {item.description && (
                      <span className="text-sm whitespace-pre-line text-muted-foreground">{item.description}</span>
                    )}
                    <span className="mt-auto text-sm">{format.number(item.price, twd)}</span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      ))}

      <Dialog open={choosing !== undefined} onOpenChange={(open) => !open && setChoosing(undefined)}>
        <DialogContent className="max-h-[90dvh] overflow-y-auto">
          {choosing && (
            <ItemForm
              key={choosing.id}
              item={choosing}
              onAdd={(line) => {
                setLines(addLine(cart.lines, line));
                setNotice(t("added", { name: choosing.name }));
                setChoosing(undefined);
              }}
            />
          )}
        </DialogContent>
      </Dialog>

      {/* 送出後購物車會消失，已點的餐點又在頁面最上方，所以在同一個位置說明已經送出。
          加入餐點時購物車本身就看得到，只需要唸給螢幕閱讀器聽。 */}
      <p
        role="status"
        className={
          notice && lines.length === 0
            ? "sticky bottom-0 -mx-4 border-t bg-background px-4 py-4 text-center font-medium"
            : "sr-only"
        }
      >
        {notice}
      </p>

      {lines.length > 0 && (
        <section aria-label={t("cart")} className="sticky bottom-0 -mx-4 border-t bg-background px-4 py-4">
          <h2 className="text-lg font-semibold">{t("cart")}</h2>
          <ul className="max-h-[35dvh] divide-y overflow-y-auto">
            {lines.map((l, index) => (
              <li key={index} className="flex items-center gap-2 py-2">
                <div className="mr-auto min-w-0">
                  <p className="font-medium">
                    {l.name ?? t("removed")} {!l.orderable && <Badge variant="destructive">{t("unavailable")}</Badge>}
                  </p>
                  <p className="text-sm text-muted-foreground">{[...l.options, l.note].filter(Boolean).join("、")}</p>
                  {l.previousPrice !== undefined && (
                    <p className="text-sm text-destructive">
                      {t("priceWas", { price: format.number(l.previousPrice, twd) })}
                    </p>
                  )}
                </div>
                <span className="text-sm">{format.number(l.subtotal, twd)}</span>
                <Stepper
                  value={l.quantity}
                  label={l.name ?? t("removed")}
                  onChange={(quantity) => setQuantity(index, quantity)}
                />
              </li>
            ))}
          </ul>
          {/* 內容出現時螢幕閱讀器才會唸，所以外層一直都在。 */}
          <div role="status" className="text-sm font-medium text-destructive">
            {lines.some((l) => l.previousPrice !== undefined) && t("pricesChanged")}
          </div>
          <ActionForm
            action={action}
            onSuccess={() => {
              setLines([]);
              setNotice(t("placed"));
            }}
            className="flex flex-col gap-3 pt-3"
          >
            {children}
            <input type="hidden" name="requestId" value={cart.requestId} />
            <input type="hidden" name="items" value={JSON.stringify(cart.lines)} />
            <input type="hidden" name="total" value={total} />
            <SubmitButton size="lg" disabled={!orderable}>
              {t("submit", { total: format.number(total, twd) })}
            </SubmitButton>
          </ActionForm>
        </section>
      )}
    </div>
  );
}

function ItemForm({ item, onAdd }: { item: MenuItem; onAdd: (line: CartLine) => void }) {
  const t = useTranslations("Ordering");
  const format = useFormatter();
  const [optionIds, setOptionIds] = useState<string[]>([]);
  const [quantity, setQuantity] = useState(1);

  return (
    <form
      className="flex flex-col gap-5"
      onSubmit={(event) => {
        event.preventDefault();
        const note = String(new FormData(event.currentTarget).get("note") ?? "").trim();
        onAdd({ itemId: item.id, optionIds, quantity, note, unitPrice: unitPrice(item, optionIds) });
      }}
    >
      <DialogHeader>
        <DialogTitle>{item.name}</DialogTitle>
      </DialogHeader>
      {item.optionGroups.map((g) => {
        const single = g.minSelect === 1 && g.maxSelect === 1;
        const full = g.maxSelect > 1 && g.options.filter((o) => optionIds.includes(o.id)).length >= g.maxSelect;
        return (
          <fieldset key={g.id} className="flex flex-col gap-2">
            <legend className="mb-2 text-sm font-medium">
              {g.name}{" "}
              <span className="font-normal text-muted-foreground">
                {single ? t("chooseOne") : t("chooseRange", { min: g.minSelect, max: g.maxSelect })}
              </span>
            </legend>
            {g.options.map((o) => (
              <label
                key={o.id}
                className="flex min-h-10 items-center gap-3 rounded-lg border px-3 py-2 text-sm hover:bg-muted has-checked:border-primary has-checked:bg-muted has-disabled:opacity-50 has-disabled:hover:bg-transparent"
              >
                <input
                  type={single ? "radio" : "checkbox"}
                  name={g.id}
                  checked={optionIds.includes(o.id)}
                  disabled={full && !optionIds.includes(o.id)}
                  onChange={() => setOptionIds(toggleOption(g, optionIds, o.id))}
                  className="size-4 accent-primary"
                />
                <span className="mr-auto">{o.name}</span>
                {o.priceDelta > 0 && <span className="text-muted-foreground">+{format.number(o.priceDelta, twd)}</span>}
              </label>
            ))}
          </fieldset>
        );
      })}
      <Field name="note" label={t("note")} maxLength={100} autoComplete="off" />
      <div className="flex items-center justify-between">
        <span className="text-sm font-medium">{t("quantity")}</span>
        <Stepper value={quantity} min={1} label={item.name} onChange={setQuantity} />
      </div>
      <Button type="submit" size="lg" disabled={!isComplete(item, optionIds)}>
        {t("add", { total: format.number(unitPrice(item, optionIds) * quantity, twd) })}
      </Button>
    </form>
  );
}

function Stepper({
  value,
  min = 0,
  label,
  onChange,
}: {
  value: number;
  min?: number;
  label: string;
  onChange: (value: number) => void;
}) {
  const t = useTranslations("Ordering");
  return (
    <div className="flex items-center gap-1">
      <Button
        type="button"
        variant="outline"
        size="icon"
        aria-label={t("less", { name: label })}
        disabled={value <= min}
        onClick={() => onChange(value - 1)}
      >
        −
      </Button>
      <span aria-live="polite" className="w-8 text-center tabular-nums">
        {value}
      </span>
      <Button
        type="button"
        variant="outline"
        size="icon"
        aria-label={t("more", { name: label })}
        disabled={value >= MAX_QUANTITY}
        onClick={() => onChange(value + 1)}
      >
        +
      </Button>
    </div>
  );
}
