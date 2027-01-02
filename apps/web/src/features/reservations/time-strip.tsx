import { cn } from "cn";
import { useTranslations } from "next-intl";

import type { Draft } from "./board";
import { bookable, type Day, freeTables, peopleAt, periodFrom, seatsOf } from "./day";

// 選時間。平常顯示每個時間坐了幾位；填寫訂位時改成還剩幾個座位，一眼看出哪些時間坐得下。
export function TimeStrip({
  day,
  times,
  time,
  draft,
  clock,
  onPick,
}: {
  day: Day;
  times: string[];
  time: string;
  draft: Draft | undefined;
  clock: (iso: string) => string;
  onPick: (clock: string) => void;
}) {
  const t = useTranslations("Reservations");
  const total = seatsOf(day.tables);

  const status = (start: string) => {
    if (!draft) {
      const people = peopleAt(day, start);
      return { used: people, label: people > 0 ? t("people", { count: people }) : "–", disabled: false };
    }
    const seats = seatsOf(freeTables(day, periodFrom(day, start, draft.editing), draft.editing));
    if (!bookable(day, start, draft.editing)) {
      return { used: 0, label: t("past"), disabled: true };
    }
    const enough = seats >= Math.max(Number(draft.partySize), 1);
    return { used: total - seats, label: enough ? t("seatsLeft", { count: seats }) : t("full"), disabled: !enough };
  };

  return (
    <div role="group" aria-label={t("times")} className="grid grid-cols-[repeat(auto-fill,minmax(4.25rem,1fr))] gap-1.5 pos:grid-cols-[repeat(auto-fill,minmax(5rem,1fr))]">
      {times.map((start) => {
        const current = start === time;
        const { used, label, disabled } = status(start);
        return (
          <button
            key={start}
            type="button"
            aria-pressed={current}
            disabled={disabled}
            onClick={() => onPick(clock(start))}
            className={cn(
              "relative overflow-hidden rounded-md border px-1 pt-1.5 pb-2.5 pos:pt-0.5 pos:pb-1.5 text-center outline-none focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50",
              current ? "border-primary ring-1 ring-primary" : "not-disabled:hover:bg-muted",
            )}
          >
            <span className={cn("block text-sm tabular-nums pos:text-xl/6 pos:font-medium", current && "font-semibold pos:font-bold")}>{clock(start)}</span>
            <span className="block text-xs text-muted-foreground pos:text-base/5">{label}</span>
            {/* 忙碌程度，和上面的文字相同，只是比較快看出尖峰。 */}
            <span
              aria-hidden
              className="absolute bottom-0 left-0 h-1 bg-primary"
              style={{ width: `${total > 0 ? Math.min((used / total) * 100, 100) : 0}%` }}
            />
          </button>
        );
      })}
    </div>
  );
}
