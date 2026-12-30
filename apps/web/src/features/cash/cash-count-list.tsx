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
    return <p className="text-muted-foreground">{t("empty")}</p>;
  }
  return (
    <ul className="flex flex-col gap-4">
      {data.counts.map((c) => (
        <li key={c.id} className={cn("flex flex-col gap-3 rounded-lg border p-4", c.replaced && "text-muted-foreground")}>
          <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
            <p className={cn("text-xl font-semibold tabular-nums", c.difference < 0 && !c.replaced && "text-destructive")}>
              {c.difference === 0
                ? t("exact")
                : t(c.difference < 0 ? "short" : "over", { amount: money(Math.abs(c.difference)) })}
            </p>
            <p className="text-sm text-muted-foreground">
              {at(c.countedAt)} · {c.countedBy} {c.replaced && <Badge variant="secondary">{t("replaced")}</Badge>}
            </p>
          </div>
          <dl className="grid max-w-sm grid-cols-[1fr_auto] gap-x-6 gap-y-1 text-sm tabular-nums">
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
            <p className="text-sm">{t("takeOut", { out: money(c.counted - c.closing), left: money(c.closing) })}</p>
          )}
          {c.note && <p className="text-sm break-words">{t("noted", { note: c.note })}</p>}
          {actions?.(c)}
        </li>
      ))}
    </ul>
  );
}
