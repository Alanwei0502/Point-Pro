"use client";

import { useFormatter, useTranslations } from "next-intl";
import { useState } from "react";

import { Input } from "@/components/ui/input";
import { countedTotal, DENOMINATIONS } from "@/lib/cash";
import { twd } from "@/lib/money";

// 每種面額有幾張，邊填邊算總額。這裡不顯示應有的金額：先知道答案就不會認真數。
export function CashFields() {
  const t = useTranslations("Cash");
  const format = useFormatter();
  const [quantities, setQuantities] = useState<Partial<Record<number, string>>>({});
  const [other, setOther] = useState("");
  const total = countedTotal(quantities, other);
  const input = { type: "number", inputMode: "numeric", min: 0, className: "w-28 text-right text-4xl font-bold tabular-nums" } as const;
  const row = "flex items-center justify-between gap-3 text-xl font-medium tabular-nums";

  return (
    <>
      <div className="grid gap-x-8 gap-y-1.5 sm:grid-cols-2">
        {DENOMINATIONS.map((d) => (
          <label key={d} className={row}>
            {t("pieces", { amount: format.number(d, twd) })}
            <Input
              {...input}
              max={9999}
              value={quantities[d] ?? ""}
              onChange={(event) => setQuantities({ ...quantities, [d]: event.target.value })}
            />
          </label>
        ))}
        <label className={row}>
          {t("other")}
          <Input {...input} max={1_000_000} value={other} onChange={(event) => setOther(event.target.value)} />
        </label>
      </div>
      <input type="hidden" name="counted" value={total} />
      <p className="text-right text-4xl font-bold tabular-nums">{t("counted", { total: format.number(total, twd) })}</p>
    </>
  );
}
