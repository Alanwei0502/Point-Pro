import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import type { ReactNode } from "react";

import { ButtonLink } from "@/components/button-link";
import type { components } from "@/lib/api/schema";
import { twd } from "@/lib/money";
import { changePercent, type Period, periods } from "@/lib/sales";

import { DayChart } from "./day-chart";

type SalesData = components["schemas"]["Sales"];

// 門市最近的營業額，給店長與管理者看。數字和門市裝置上的「帳單」頁一致。
export function Sales({ sales, period, href }: { sales: SalesData; period: Period; href: string }) {
  const t = useTranslations("Sales");
  const methods = useTranslations("PaymentMethod");
  const format = useFormatter();
  const share = (total: number) => format.number(sales.total > 0 ? total / sales.total : 0, { style: "percent" });

  return (
    <section aria-labelledby="sales" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 id="sales" className="text-lg font-semibold">
          {t("title")}
        </h2>
        <nav aria-label={t("period")} className="flex gap-2">
          {periods.map((days) => (
            <ButtonLink
              key={days}
              href={`${href}?days=${days}`}
              variant={days === period ? "default" : "outline"}
              aria-current={days === period ? "page" : undefined}
            >
              {t("days", { days })}
            </ButtonLink>
          ))}
        </nav>
      </div>
      {sales.billCount === 0 ? (
        <p className="text-muted-foreground">{t("empty", { days: period })}</p>
      ) : (
        <>
          <dl className="grid grid-cols-2 gap-4 sm:grid-cols-3">
            <Figure label={t("total")} value={format.number(sales.total, twd)} className="max-sm:col-span-2">
              <Change sales={sales} period={period} />
              {sales.discount > 0 && (
                <dd className="text-sm text-muted-foreground">
                  {t("discount", { amount: format.number(sales.discount, twd) })}
                </dd>
              )}
              {sales.serviceCharge > 0 && (
                <dd className="text-sm text-muted-foreground">
                  {t("serviceCharge", { amount: format.number(sales.serviceCharge, twd) })}
                </dd>
              )}
            </Figure>
            <Figure label={t("billCount")} value={format.number(sales.billCount)} />
            <Figure label={t("average")} value={format.number(Math.round(sales.total / sales.billCount), twd)} />
          </dl>
          {/* 只有一天就只有一根直條，沒有東西可以比。 */}
          {period > 1 && <DayChart days={sales.days} />}
          <div className="grid items-start gap-4 md:grid-cols-2">
            <Ranking
              title={t("items")}
              hint={t("itemsHint")}
              rows={sales.items.map((i) => ({
                name: i.name,
                size: i.quantity,
                value: t("quantity", { count: i.quantity }),
                detail: format.number(i.total, twd),
              }))}
            />
            <Ranking
              title={t("methods")}
              rows={sales.methods.map((m) => ({
                name: m.methodName ?? methods(m.method),
                size: m.total,
                value: format.number(m.total, twd),
                detail: share(m.total),
              }))}
            />
          </div>
        </>
      )}
    </section>
  );
}

function Figure({
  label,
  value,
  className,
  children,
}: {
  label: string;
  value: string;
  className?: string;
  children?: ReactNode;
}) {
  return (
    <div className={cn("rounded-lg border p-4", className)}>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="text-2xl font-semibold">{value}</dd>
      {children}
    </div>
  );
}

function Change({ sales, period }: { sales: SalesData; period: Period }) {
  const t = useTranslations("Sales");
  const format = useFormatter();
  const change = changePercent(sales.total, sales.previousTotal);
  if (change === undefined) {
    return null;
  }
  const values = {
    previous: t("previous", { days: period }),
    percent: format.number(Math.abs(change) / 100, { style: "percent" }),
  };
  return (
    <dd className="text-sm text-muted-foreground">
      {change === 0 ? t("same", values) : change > 0 ? `▲ ${t("up", values)}` : `▼ ${t("down", values)}`}
    </dd>
  );
}

type Row = { name: string; size: number; value: string; detail: string };

// 橫條的長度和第一名比，名稱與數字都寫出來，不用對照刻度。
function Ranking({ title, hint, rows }: { title: string; hint?: string; rows: Row[] }) {
  const max = Math.max(1, ...rows.map((r) => r.size)); // 全部折到 0 元時不能除以 0
  return (
    <section className="flex flex-col gap-3 rounded-lg border p-4">
      <div className="flex items-baseline justify-between gap-3">
        <h3 className="font-semibold">{title}</h3>
        {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
      </div>
      <ol className="flex flex-col gap-3 text-sm">
        {rows.map((r, i) => (
          <li key={i} className="flex flex-col gap-1">
            <div className="flex items-baseline gap-3">
              <span className="mr-auto min-w-0 break-words">{r.name}</span>
              <span className="font-medium whitespace-nowrap tabular-nums">{r.value}</span>
              <span className="min-w-16 text-right whitespace-nowrap text-muted-foreground tabular-nums">{r.detail}</span>
            </div>
            <div aria-hidden className="h-1.5 rounded-r-full bg-chart-2" style={{ width: `${(r.size / max) * 100}%` }} />
          </li>
        ))}
      </ol>
    </section>
  );
}
