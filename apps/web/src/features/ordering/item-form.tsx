import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import { useState } from "react";

import { Field } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { type CartLine, isComplete, type Items, linePrice, type MenuItem, type SetPick, toggleOption } from "@/lib/cart";
import { twd } from "@/lib/money";

import { Quantity } from "./quantity";

// 選擇一道餐點的選項、備註與份數；套餐則是選裡面的每一道。有 line 時是修改購物車裡的那一行。
export function ItemForm({
  item,
  items,
  soldOut,
  line,
  compact = false,
  onSubmit,
}: {
  item: MenuItem;
  items: Items;
  soldOut: Set<string>;
  line?: CartLine;
  // 選項排成兩欄，門市裝置上不用捲動就能全部看到。
  compact?: boolean;
  onSubmit: (line: CartLine) => void;
}) {
  const t = useTranslations("Ordering");
  const format = useFormatter();
  const [optionIds, setOptionIds] = useState(() => knownOptions(item, line?.optionIds));
  const [slots, setSlots] = useState(() => initialSlots(item, items, soldOut, line?.picks));
  const [quantity, setQuantity] = useState(line?.quantity ?? 1);

  const picks = slots.flat().filter((p) => p !== undefined);
  const chosen = { optionIds, picks };
  const price = linePrice(item, chosen, items);

  return (
    <form
      className="flex flex-col gap-5 pos:gap-3"
      onSubmit={(event) => {
        event.preventDefault();
        const note = String(new FormData(event.currentTarget).get("note") ?? "").trim();
        onSubmit({ itemId: item.id, ...chosen, quantity, note, unitPrice: price });
      }}
    >
      <DialogHeader>
        <DialogTitle>{item.name}</DialogTitle>
      </DialogHeader>
      <OptionFields item={item} optionIds={optionIds} compact={compact} onChange={setOptionIds} />
      {item.setGroups.map((g, i) =>
        slots[i].map((pick, n) => (
          <SetSlot
            key={`${g.id}-${n}`}
            name={`${g.id}-${n}`}
            title={g.count > 1 ? t("setSlot", { group: g.name, number: n + 1 }) : g.name}
            group={g}
            pick={pick}
            items={items}
            soldOut={soldOut}
            compact={compact}
            onChange={(next) => setSlots((all) => all.map((s, j) => (j === i ? s.map((p, m) => (m === n ? next : p)) : s)))}
          />
        )),
      )}
      <Field name="note" label={t("note")} defaultValue={line?.note} maxLength={100} autoComplete="off" />
      <div className="flex items-center justify-between">
        <span className="text-sm font-medium pos:text-lg">{t("quantity")}</span>
        <Quantity value={quantity} min={1} label={item.name} onChange={setQuantity} />
      </div>
      <Button type="submit" size="lg" className="pos:h-16 pos:text-2xl pos:font-semibold" disabled={!isComplete(item, chosen, items, soldOut)}>
        {t(line ? "saveLine" : "add", { total: format.number(price * quantity, twd) })}
      </Button>
    </form>
  );
}

// 加入之後被店家刪掉的選項已經看不到，留著就永遠不能送出。
function knownOptions(item: MenuItem, optionIds: string[] = []) {
  const known = new Set(item.optionGroups.flatMap((g) => g.options.map((o) => o.id)));
  return optionIds.filter((id) => known.has(id));
}

// 每個分組要選幾個就有幾格。只有一個選擇時直接選好；之前選的已經不能點時要重新選。
function initialSlots(item: MenuItem, items: Items, soldOut: Set<string>, picks: SetPick[] = []): (SetPick | undefined)[][] {
  return item.setGroups.map((g) => {
    const orderable = g.choices.filter((c) => items.has(c.itemId) && !soldOut.has(c.itemId));
    const before = picks.flatMap((p) => {
      const chosen = items.get(orderable.find((c) => c.id === p.choiceId)?.itemId ?? "");
      return chosen ? [{ choiceId: p.choiceId, optionIds: knownOptions(chosen, p.optionIds) }] : [];
    });
    const only = g.choices.length === 1 && orderable.length === 1 ? { choiceId: orderable[0].id, optionIds: [] } : undefined;
    return Array.from({ length: g.count }, (_, n) => before[n] ?? only);
  });
}

const choiceClass =
  "flex min-h-12 items-center gap-3 rounded-lg border px-3 py-2 text-sm hover:bg-muted has-checked:border-primary has-checked:bg-muted pos:min-h-14 pos:text-xl/6 pos:font-medium has-disabled:opacity-50 has-disabled:hover:bg-transparent";

// 套餐裡的一格：先選餐點，再選這道餐點自己的選項。
function SetSlot({
  name,
  title,
  group,
  pick,
  items,
  soldOut,
  compact,
  onChange,
}: {
  name: string;
  title: string;
  group: MenuItem["setGroups"][number];
  pick?: SetPick;
  items: Items;
  soldOut: Set<string>;
  compact: boolean;
  onChange: (pick: SetPick) => void;
}) {
  const t = useTranslations("Ordering");
  const shop = useTranslations("Shop");
  const format = useFormatter();
  const chosen = items.get(group.choices.find((c) => c.id === pick?.choiceId)?.itemId ?? "");
  return (
    <div className="flex flex-col gap-3">
      <fieldset>
        <legend className="mb-2 text-sm font-medium pos:mb-1 pos:text-lg">
          {title} <span className="font-normal text-muted-foreground">{t("chooseOne")}</span>
        </legend>
        <div className={cn("grid gap-2", compact && "grid-cols-2 sm:grid-cols-3")}>
          {group.choices.map((c) => (
            <label key={c.id} className={choiceClass}>
              <input
                type="radio"
                name={name}
                checked={pick?.choiceId === c.id}
                disabled={soldOut.has(c.itemId)}
                onChange={() => onChange({ choiceId: c.id, optionIds: [] })}
                className="size-4 shrink-0 accent-primary pos:size-6"
              />
              <span className="mr-auto">{items.get(c.itemId)?.name}</span>
              {soldOut.has(c.itemId) && <Badge variant="secondary">{shop("soldOut")}</Badge>}
              {c.priceDelta > 0 && <span className="text-muted-foreground">+{format.number(c.priceDelta, twd)}</span>}
            </label>
          ))}
        </div>
      </fieldset>
      {pick && chosen && chosen.optionGroups.length > 0 && (
        <div className="flex flex-col gap-4 border-l-2 pl-3">
          <OptionFields
            item={chosen}
            prefix={name}
            of={chosen.name}
            optionIds={pick.optionIds}
            compact={compact}
            onChange={(optionIds) => onChange({ ...pick, optionIds })}
          />
        </div>
      )}
    </div>
  );
}

// 一道餐點的選項群組。套餐裡同一道可能選兩次，所以欄位名稱要加上 prefix；of 是哪一道的選項。
function OptionFields({
  item,
  prefix = "",
  of,
  optionIds,
  compact,
  onChange,
}: {
  item: MenuItem;
  prefix?: string;
  of?: string;
  optionIds: string[];
  compact: boolean;
  onChange: (optionIds: string[]) => void;
}) {
  const t = useTranslations("Ordering");
  const format = useFormatter();
  return item.optionGroups.map((g) => {
    const single = g.minSelect === 1 && g.maxSelect === 1;
    const full = g.maxSelect > 1 && g.options.filter((o) => optionIds.includes(o.id)).length >= g.maxSelect;
    return (
      <fieldset key={g.id}>
        <legend className="mb-2 text-sm font-medium pos:mb-1 pos:text-lg">
          {of ? t("optionOf", { item: of, group: g.name }) : g.name}{" "}
          <span className="font-normal text-muted-foreground">
            {single ? t("chooseOne") : t("chooseRange", { min: g.minSelect, max: g.maxSelect })}
          </span>
        </legend>
        <div className={cn("grid gap-2", compact && "grid-cols-2")}>
          {g.options.map((o) => (
            <label key={o.id} className={choiceClass}>
              <input
                type={single ? "radio" : "checkbox"}
                name={prefix + g.id}
                checked={optionIds.includes(o.id)}
                disabled={full && !optionIds.includes(o.id)}
                onChange={() => onChange(toggleOption(g, optionIds, o.id))}
                className="size-4 shrink-0 accent-primary pos:size-6"
              />
              <span className="mr-auto">{o.name}</span>
              {o.priceDelta > 0 && <span className="text-muted-foreground">+{format.number(o.priceDelta, twd)}</span>}
            </label>
          ))}
        </div>
      </fieldset>
    );
  });
}
