import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";

import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { components } from "@/lib/api/schema";
import { calendarDate, shortDayFormat } from "@/lib/date";
import { twd } from "@/lib/money";
import { axisTop } from "@/lib/sales";

const dateFormat = { timeZone: "UTC", month: "numeric", day: "numeric" } as const;
const weekdayFormat = { timeZone: "UTC", weekday: "narrow" } as const;

// 每天一根直條。圖只給眼睛看；確切的數字在下面的表格，鍵盤、螢幕閱讀器與觸控都用得到。
export function DayChart({ days }: { days: components["schemas"]["SalesDay"][] }) {
  const t = useTranslations("Sales");
  const format = useFormatter();
  const top = axisTop(Math.max(...days.map((d) => d.total)));
  // 天數多的時候每星期標一次，從今天往回算。
  const labelEvery = days.length > 14 ? 7 : 1;

  return (
    <section className="flex flex-col gap-3 rounded-lg border p-4">
      <h3 className="font-semibold">{t("byDay")}</h3>
      <div aria-hidden className="grid grid-cols-[auto_1fr] gap-x-2 pt-2 text-xs text-muted-foreground tabular-nums">
        <div className="flex h-48 flex-col justify-between text-right">
          {[top, top / 2, 0].map((tick) => (
            <span key={tick} className="-my-2 leading-4">
              {format.number(tick, twd)}
            </span>
          ))}
        </div>
        <div className="relative h-48">
          <div className="absolute inset-0 flex flex-col justify-between">
            {[0, 1, 2].map((line) => (
              <div key={line} className="-mb-px border-t" />
            ))}
          </div>
          <div className="absolute inset-0 flex">
            {days.map((d, i) => (
              // 整個直欄都能觸發，不用剛好指到直條。
              <div key={d.date} className="group relative flex flex-1 items-end justify-center px-px hover:bg-muted/60">
                <div
                  data-testid="sales-bar"
                  className="w-full max-w-6 rounded-t bg-chart-2 group-hover:bg-foreground"
                  style={{ height: `${(d.total / top) * 100}%` }}
                />
                <div
                  className={cn(
                    "pointer-events-none absolute top-0 z-10 hidden rounded-md border bg-popover px-3 py-2 whitespace-nowrap text-popover-foreground shadow-md group-hover:block",
                    i < days.length / 2 ? "left-full" : "right-full",
                  )}
                >
                  <p>{format.dateTime(calendarDate(d.date), shortDayFormat)}</p>
                  <p className="text-sm font-semibold">{format.number(d.total, twd)}</p>
                  <p>{t("bills", { count: d.billCount })}</p>
                </div>
              </div>
            ))}
          </div>
        </div>
        <div className="col-start-2 flex pt-2">
          {days.map((d, i) => (
            <div key={d.date} className="flex w-0 flex-1 flex-col items-center whitespace-nowrap">
              {(days.length - 1 - i) % labelEvery === 0 && (
                <>
                  {/* 手機放不下每一天的日期，隔一天標一次；星期幾都留著。 */}
                  <span className={cn(labelEvery === 1 && (days.length - 1 - i) % 2 === 1 && "max-sm:invisible")}>
                    {format.dateTime(calendarDate(d.date), dateFormat)}
                  </span>
                  <span>{format.dateTime(calendarDate(d.date), weekdayFormat)}</span>
                </>
              )}
            </div>
          ))}
        </div>
      </div>
      <details>
        <summary className="w-fit cursor-pointer py-1 text-sm text-muted-foreground pointer-coarse:py-3">{t("table")}</summary>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("date")}</TableHead>
              <TableHead className="text-right">{t("total")}</TableHead>
              <TableHead className="text-right">{t("billCount")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {days.toReversed().map((d) => (
              <TableRow key={d.date}>
                <TableCell>{format.dateTime(calendarDate(d.date), shortDayFormat)}</TableCell>
                <TableCell className="text-right tabular-nums">{format.number(d.total, twd)}</TableCell>
                <TableCell className="text-right tabular-nums">{d.billCount}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </details>
    </section>
  );
}
