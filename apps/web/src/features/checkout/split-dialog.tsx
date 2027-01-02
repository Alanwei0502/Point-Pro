"use client";

import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import { type ComponentProps, useState } from "react";

import type { ActionForm } from "@/components/forms/action-form";
import { FormDialog } from "@/components/forms/form-dialog";
import { Button } from "@/components/ui/button";
import { Quantity } from "@/features/ordering/quantity";
import { twd } from "@/lib/money";
import {
  type Assignment,
  evenShares,
  isComplete,
  maxParts,
  minParts,
  shareSubtotal,
  type SplitLine,
  toShares,
  unassigned,
} from "@/lib/split";

type Props = {
  where: string; // 哪一桌
  total: number;
  people: number;
  lines: SplitLine[];
  // 有折扣或服務費時，說明每一份怎麼分攤。
  adjusted: boolean;
  action: ComponentProps<typeof ActionForm>["action"];
};

const choiceClass =
  "flex min-h-14 items-center justify-center rounded-lg border px-3 text-center text-lg font-semibold has-checked:border-primary has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50";

// 拆帳：均分，或決定每一份包含哪些餐點。
export function SplitDialog({ where, total, people, lines, adjusted, action }: Props) {
  const t = useTranslations("Split");
  const [mode, setMode] = useState<"evenly" | "items">("evenly");
  const [parts, setParts] = useState(Math.min(Math.max(people, minParts), maxParts));
  const [shares, setShares] = useState<Assignment>([{}, {}]);
  const ready = mode === "evenly" ? total >= parts : isComplete(lines, shares);

  return (
    <FormDialog
      trigger={t("split")}
      triggerProps={{ variant: "outline" }}
      subject={where}
      title={t("title")}
      submit={t("confirm", { count: mode === "evenly" ? parts : shares.length })}
      submitProps={{ size: "lg", className: "h-16 text-2xl font-semibold", disabled: !ready }}
      action={action}
    >
      <input type="hidden" name="total" value={total} />
      <input type="hidden" name="split" value={JSON.stringify(mode === "evenly" ? { parts } : { shares: toShares(shares) })} />
      <fieldset className="grid grid-cols-2 gap-2">
        <legend className="sr-only">{t("title")}</legend>
        {(["evenly", "items"] as const).map((m) => (
          <label key={m} className={choiceClass}>
            <input type="radio" name="mode" value={m} checked={mode === m} onChange={() => setMode(m)} className="sr-only" />
            {t(m)}
          </label>
        ))}
      </fieldset>
      {mode === "evenly" ? (
        <Evenly total={total} parts={parts} onChange={setParts} />
      ) : (
        <ByItems lines={lines} shares={shares} adjusted={adjusted} onChange={setShares} />
      )}
    </FormDialog>
  );
}

function Evenly({ total, parts, onChange }: { total: number; parts: number; onChange: (parts: number) => void }) {
  const t = useTranslations("Split");
  const format = useFormatter();
  const [first, other] = evenShares(total, parts).map((amount) => format.number(amount, twd));
  return (
    <>
      <div className="flex items-center justify-between gap-3">
        <span className="text-xl font-semibold">{t("parts")}</span>
        <Quantity value={parts} min={minParts} max={maxParts} label={t("parts")} onChange={onChange} />
      </div>
      <p role="status" className="text-3xl font-bold tabular-nums">
        {total < parts
          ? t("tooMany")
          : first === other
            ? t("each", { amount: first })
            : t("firstAndOthers", { first, other })}
      </p>
    </>
  );
}

function ByItems({
  lines,
  shares,
  adjusted,
  onChange,
}: {
  lines: SplitLine[];
  shares: Assignment;
  adjusted: boolean;
  onChange: (shares: Assignment) => void;
}) {
  const t = useTranslations("Split");
  const format = useFormatter();
  const [selected, setSelected] = useState(0);
  const current = shares[selected];
  const assign = (changes: Assignment[number]) =>
    onChange(shares.map((s, i) => (i === selected ? { ...s, ...changes } : s)));
  const left = lines.reduce((sum, l) => sum + unassigned(l, shares), 0);

  return (
    <>
      <fieldset className="flex flex-wrap gap-2">
        <legend className="mb-1 text-lg">{t("choose")}</legend>
        {shares.map((s, i) => (
          <label key={i} className={cn(choiceClass, "flex-col leading-tight")}>
            <input
              type="radio"
              name="share"
              value={i}
              checked={selected === i}
              onChange={() => setSelected(i)}
              className="sr-only"
            />
            <span>{t("share", { number: i + 1 })}</span>
            <span className="tabular-nums">{format.number(shareSubtotal(lines, s), twd)}</span>
          </label>
        ))}
        {shares.length < maxParts && (
          <Button
            variant="outline"
            className="min-h-14"
            onClick={() => {
              onChange([...shares, {}]);
              setSelected(shares.length);
            }}
          >
            {t("add")}
          </Button>
        )}
        {shares.length > minParts && (
          <Button
            variant="ghost"
            className="min-h-14"
            onClick={() => {
              onChange(shares.filter((_, i) => i !== selected)); // 裡面的餐點回到還沒分
              setSelected(Math.max(selected - 1, 0));
            }}
          >
            {t("remove", { number: selected + 1 })}
          </Button>
        )}
      </fieldset>
      <ul className="divide-y rounded-lg border">
        {lines.map((l) => {
          const mine = current[l.id] ?? 0;
          const rest = unassigned(l, shares);
          return (
            <li key={l.id} className="flex items-center gap-3 py-2 pr-1 pl-3">
              <div className="mr-auto min-w-0 text-base">
                <p className="text-xl/7 font-semibold break-words">{l.name}</p>
                {l.options && <p className="break-words text-muted-foreground">{l.options}</p>}
                <p className={rest > 0 ? "font-medium" : "text-muted-foreground"}>
                  {format.number(l.unitPrice, twd)} · {rest > 0 ? t("left", { count: rest }) : t("assigned")}
                </p>
              </div>
              <Quantity value={mine} max={mine + rest} label={l.name} onChange={(quantity) => assign({ [l.id]: quantity })} />
            </li>
          );
        })}
      </ul>
      {left > 0 && (
        <Button
          variant="outline"
          className="min-h-14"
          onClick={() => assign(Object.fromEntries(lines.map((l) => [l.id, (current[l.id] ?? 0) + unassigned(l, shares)])))}
        >
          {t("takeRest", { number: selected + 1 })}
        </Button>
      )}
      <p role="status" className="text-lg text-muted-foreground">
        {left > 0 ? t("leftTotal", { count: left }) : isComplete(lines, shares) ? t("ready") : t("emptyShare")}
        {adjusted && ` ${t("adjusted")}`}
      </p>
    </>
  );
}
