import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import { useState } from "react";

import { Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { type CartLine, isComplete, type MenuItem, toggleOption, unitPrice } from "@/lib/cart";
import { twd } from "@/lib/money";

import { Quantity } from "./quantity";

// 選擇一道餐點的選項、備註與份數。有 line 時是修改購物車裡的那一行。
export function ItemForm({
  item,
  line,
  compact,
  onSubmit,
}: {
  item: MenuItem;
  line?: CartLine;
  // 選項排成兩欄，門市裝置上不用捲動就能全部看到。
  compact?: boolean;
  onSubmit: (line: CartLine) => void;
}) {
  const t = useTranslations("Ordering");
  const format = useFormatter();
  const [optionIds, setOptionIds] = useState<string[]>(() => {
    // 加入之後被店家刪掉的選項已經看不到，留著就永遠不能送出。
    const known = new Set(item.optionGroups.flatMap((g) => g.options.map((o) => o.id)));
    return line?.optionIds.filter((id) => known.has(id)) ?? [];
  });
  const [quantity, setQuantity] = useState(line?.quantity ?? 1);
  const total = format.number(unitPrice(item, optionIds) * quantity, twd);

  return (
    <form
      className="flex flex-col gap-5"
      onSubmit={(event) => {
        event.preventDefault();
        const note = String(new FormData(event.currentTarget).get("note") ?? "").trim();
        onSubmit({ itemId: item.id, optionIds, quantity, note, unitPrice: unitPrice(item, optionIds) });
      }}
    >
      <DialogHeader>
        <DialogTitle>{item.name}</DialogTitle>
      </DialogHeader>
      {item.optionGroups.map((g) => {
        const single = g.minSelect === 1 && g.maxSelect === 1;
        const full = g.maxSelect > 1 && g.options.filter((o) => optionIds.includes(o.id)).length >= g.maxSelect;
        return (
          <fieldset key={g.id}>
            <legend className="mb-2 text-sm font-medium">
              {g.name}{" "}
              <span className="font-normal text-muted-foreground">
                {single ? t("chooseOne") : t("chooseRange", { min: g.minSelect, max: g.maxSelect })}
              </span>
            </legend>
            <div className={cn("grid gap-2", compact && "grid-cols-2")}>
              {g.options.map((o) => (
                <label
                  key={o.id}
                  className="flex min-h-12 items-center gap-3 rounded-lg border px-3 py-2 text-sm hover:bg-muted has-checked:border-primary has-checked:bg-muted has-disabled:opacity-50 has-disabled:hover:bg-transparent"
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
                  {o.priceDelta > 0 && (
                    <span className="text-muted-foreground">+{format.number(o.priceDelta, twd)}</span>
                  )}
                </label>
              ))}
            </div>
          </fieldset>
        );
      })}
      <Field name="note" label={t("note")} defaultValue={line?.note} maxLength={100} autoComplete="off" />
      <div className="flex items-center justify-between">
        <span className="text-sm font-medium">{t("quantity")}</span>
        <Quantity value={quantity} min={1} label={item.name} onChange={setQuantity} />
      </div>
      <Button type="submit" size="lg" disabled={!isComplete(item, optionIds)}>
        {t(line ? "saveLine" : "add", { total })}
      </Button>
    </form>
  );
}
