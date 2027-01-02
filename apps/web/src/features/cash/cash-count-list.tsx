import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import type { ReactNode } from "react";

import { Badge } from "@/components/ui/badge";
import type { components } from "@/lib/api/schema";
import { dateIn, stampFormat } from "@/lib/date";
import { twd } from "@/lib/money";

type CashCounts = components["schemas"]["CashCounts"];
type CashCount = CashCounts["counts"][number];

// 最近的現金清點，新的在前面。門市裝置與後台共用，只有裝置上可以操作。
export function CashCountList({ data, actions }: { data: CashCounts; actions?: (count: CashCount) => ReactNode }) {
  const t = useTranslations("Cash");
  const format = useFormatter();
  const today = dateIn(new Date().toISOString(), data.timeZone);
  const at = (iso: string) => format.dateTime(new Date(iso), stampFormat(iso, today, data.timeZone));
  const money = (amount: number) => format.number(amount, twd);

  if (data.counts.length === 0) {
    return <p className="text-muted-foreground pos:text-xl">{t("empty")}</p>;
  }
  return (
    <ul className="flex flex-col gap-4 pos:grid pos:grid-cols-[repeat(auto-fill,minmax(min(100%,24rem),1fr))] pos:gap-2">
      {data.counts.map((c) => (
        <li key={c.id} className={cn("flex flex-col gap-3 rounded-lg border p-4 pos:gap-2 pos:p-3", c.replaced && "text-muted-foreground")}>
          <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
            <p className={cn("text-xl font-semibold tabular-nums pos:text-3xl pos:font-bold", c.difference < 0 && !c.replaced && "text-destructive")}>
              {c.difference === 0
                ? t("exact")
                : t(c.difference < 0 ? "short" : "over", { amount: money(Math.abs(c.difference)) })}
            </p>
            <p className="text-sm text-muted-foreground pos:text-base">
              {at(c.countedAt)} · {c.countedBy} {c.replaced && <Badge variant="secondary">{t("replaced")}</Badge>}
            </p>
          </div>
          <dl className="grid max-w-sm grid-cols-[1fr_auto] gap-x-6 gap-y-1 text-sm tabular-nums pos:max-w-none pos:gap-y-0 pos:text-lg">
            {[
              { label: t("opening"), amount: c.opening },
              { label: t("received", { since: at(c.since) }), amount: c.received },
              { label: t("expected"), amount: c.expected },
              { label: t("actual"), amount: c.counted },
            ].map((r) => (
              <div key={r.label} className="col-span-2 grid grid-cols-subgrid">
                <dt>{r.label}</dt>
                <dd className="text-right">{money(r.amount)}</dd>
              </div>
            ))}
          </dl>
          {!c.replaced && (
            <p className="text-sm pos:text-lg pos:font-semibold">{t("takeOut", { out: money(c.counted - c.closing), left: money(c.closing) })}</p>
          )}
          {c.note && <p className="text-sm break-words pos:text-lg">{t("noted", { note: c.note })}</p>}
          {actions?.(c)}
        </li>
      ))}
    </ul>
  );
}
