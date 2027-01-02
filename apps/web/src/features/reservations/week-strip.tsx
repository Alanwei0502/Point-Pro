import { cn } from "cn";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useFormatter, useTranslations } from "next-intl";

import { ButtonLink } from "@/components/button-link";
import { Link } from "@/components/link";
import { Input } from "@/components/ui/input";
import { addDays, calendarDate, dayFormat } from "@/lib/date";

import type { Day } from "./day";

// 一週的日期與每天的組數，看得出哪天忙。日期放在網址，重新整理也不會不見。
export function WeekStrip({
  day,
  today,
  href,
  onPick,
}: {
  day: Day;
  today: string;
  href: string;
  onPick: (date: string) => void;
}) {
  const t = useTranslations("Reservations");
  const format = useFormatter();
  const to = (date: string) => ({ href: `${href}?date=${date}`, scroll: false });

  return (
    <nav aria-label={t("week")} className="flex flex-col gap-2 pos:contents">
      <div className="flex flex-wrap items-center gap-2">
        <ButtonLink {...to(addDays(day.date, -7))} variant="outline" size="icon" aria-label={t("previousWeek")}>
          <ChevronLeft aria-hidden />
        </ButtonLink>
        <ButtonLink {...to(addDays(day.date, 7))} variant="outline" size="icon" aria-label={t("nextWeek")}>
          <ChevronRight aria-hidden />
        </ButtonLink>
        <ButtonLink {...to(today)} variant="outline">
          {t("today")}
        </ButtonLink>
        <Input
          // key 讓換日期之後，輸入框跟著顯示新的日期。
          key={day.date}
          type="date"
          aria-label={t("pickDate")}
          defaultValue={day.date}
          // 用鍵盤輸入年份時，每按一個數字都會觸發；0002 年這種還沒打完的不算。
          min="2020-01-01"
          max="2099-12-31"
          onChange={(event) => {
            const { value, validity } = event.target;
            if (value && value !== day.date && validity.valid) {
              onPick(value);
            }
          }}
          className="w-40 pos:w-44"
        />
      </div>
      <ul className="grid min-w-0 grid-cols-7 gap-1 sm:gap-2 pos:order-2 pos:w-full pos:sm:gap-1">
        {day.week.map((d) => {
          const current = d.date === day.date;
          const date = calendarDate(d.date);
          return (
            <li key={d.date} className="min-w-0">
              <Link
                {...to(d.date)}
                aria-current={current ? "date" : undefined}
                className={cn(
                  "flex h-full flex-col items-center gap-0.5 rounded-lg border px-1 py-2 text-center text-xs outline-none pos:text-base/5 pos:lg:grid pos:lg:grid-cols-[auto_auto] pos:lg:items-baseline pos:lg:justify-center pos:lg:gap-x-2 pos:lg:py-1 focus-visible:ring-3 focus-visible:ring-ring/50",
                  current ? "border-primary bg-primary text-primary-foreground" : "hover:bg-muted",
                )}
              >
                <span className="sr-only">{format.dateTime(date, dayFormat)}</span>
                <span aria-hidden>
                  {d.date === today ? t("today") : format.dateTime(date, { timeZone: "UTC", weekday: "short" })}
                </span>
                <span aria-hidden className="text-sm leading-tight font-semibold tabular-nums sm:text-lg sm:leading-none pos:lg:text-2xl/7">
                  {format.dateTime(date, { timeZone: "UTC", month: "numeric", day: "numeric" })}
                </span>
                {d.reservations > 0 ? (
                  <>
                    <span>{t("groups", { count: d.reservations })}</span>
                    <span className="max-sm:sr-only">{t("people", { count: d.people })}</span>
                  </>
                ) : (
                  <span className={cn("pos:lg:col-span-2", !current && "text-muted-foreground")}>{d.open ? "–" : t("dayClosed")}</span>
                )}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
