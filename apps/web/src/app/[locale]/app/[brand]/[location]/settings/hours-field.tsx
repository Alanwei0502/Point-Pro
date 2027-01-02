"use client";

import { PlusIcon, XIcon } from "lucide-react";
import { useFormatter, useTranslations } from "next-intl";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { components } from "@/lib/api/schema";

type Hours = components["schemas"]["OpeningHours"];

const week = [1, 2, 3, 4, 5, 6, 0]; // 從星期一開始顯示

// 每天可以有好幾段營業時間（例如午餐與晚餐），沒有任何一段就是公休。
export function HoursField({ initial }: { initial: Hours[] }) {
  const t = useTranslations("Settings");
  const format = useFormatter();
  const [hours, setHours] = useState(() => initial.map((h, id) => ({ ...h, id })));
  const [nextId, setNextId] = useState(initial.length);

  const update = (id: number, change: Partial<Hours>) =>
    setHours(hours.map((h) => (h.id === id ? { ...h, ...change } : h)));

  return (
    <fieldset className="flex min-w-0 flex-col gap-2">
      <legend className="mb-1.5 text-sm font-medium">{t("hours")}</legend>
      <input
        type="hidden"
        name="hours"
        value={JSON.stringify(hours.map(({ weekday, opensAt, closesAt }) => ({ weekday, opensAt, closesAt })))}
      />
      <ul className="divide-y rounded-lg border">
        {week.map((weekday) => {
          // 2023-01-01 是星期日。
          const name = format.dateTime(new Date(Date.UTC(2023, 0, 1 + weekday)), { weekday: "long", timeZone: "UTC" });
          const periods = hours.filter((h) => h.weekday === weekday);
          return (
            // 手機放不下一整列，時間換到下一行。
            <li key={weekday} className="flex flex-wrap items-start justify-between gap-x-3 gap-y-2 p-3 sm:flex-nowrap">
              <span className="w-24 pt-1.5 text-sm">{name}</span>
              <div className="order-last flex w-full min-w-0 flex-col gap-2 sm:order-none sm:w-auto sm:flex-1">
                {periods.length === 0 && <span className="pt-1.5 text-sm text-muted-foreground">{t("closed")}</span>}
                {periods.map((h) => (
                  <div key={h.id} className="flex items-center gap-2">
                    <Input
                      type="time"
                      required
                      className="w-32"
                      aria-label={t("opensAt", { day: name })}
                      value={h.opensAt}
                      onChange={(e) => update(h.id, { opensAt: e.target.value })}
                    />
                    –
                    <Input
                      type="time"
                      required
                      className="w-32"
                      aria-label={t("closesAt", { day: name })}
                      value={h.closesAt}
                      onChange={(e) => update(h.id, { closesAt: e.target.value })}
                    />
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t("removeHours", { day: name })}
                      onClick={() => setHours(hours.filter((x) => x.id !== h.id))}
                    >
                      <XIcon />
                    </Button>
                  </div>
                ))}
              </div>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={t("addHours", { day: name })}
                onClick={() => {
                  // 第二段從前一段結束之後開始，比較不用改。
                  const last = periods.at(-1);
                  setHours([
                    ...hours,
                    { id: nextId, weekday, opensAt: last?.closesAt ?? "11:00", closesAt: "21:00" },
                  ]);
                  setNextId(nextId + 1);
                }}
              >
                <PlusIcon />
              </Button>
            </li>
          );
        })}
      </ul>
    </fieldset>
  );
}
